package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"shopai/internal/httpx"
)

// streamer — провайдер, который умеет отдавать ответ по частям.
type streamer interface {
	Stream(ctx context.Context, system, user string, onDelta func(string)) (string, error)
}

// Stream возвращает весь ответ, а по пути передаёт его части в onDelta.
func (c *httpClient) Stream(ctx context.Context, system, user string, onDelta func(string)) (string, error) {
	resp, err := c.post(ctx, system, user, true)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		// Провайдер не поддерживает поток и прислал ответ целиком.
		text, err := readCompletion(resp.Body)
		if err == nil {
			onDelta(text)
		}
		return text, err
	}
	var text strings.Builder
	finished := false
	lines := bufio.NewScanner(io.LimitReader(resp.Body, 4<<20))
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if string(data) == "[DONE]" {
			finished = true
			break
		}
		var chunk struct {
			Error   json.RawMessage `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err = json.Unmarshal(data, &chunk); err != nil {
			return "", err
		}
		if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
			return "", fmt.Errorf("llm stream error: %s", chunk.Error)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		if part := chunk.Choices[0].Delta.Content; part != "" {
			text.WriteString(part)
			onDelta(part)
		}
		finished = finished || chunk.Choices[0].FinishReason != ""
	}
	if err = lines.Err(); err != nil {
		return "", err
	}
	if !finished {
		return "", errors.New("llm stream was cut off")
	}
	out := strings.TrimSpace(text.String())
	if out == "" {
		return "", errors.New("llm returned empty content")
	}
	return out, nil
}

// reply отвечает клиенту обычным JSON или, если он просил text/event-stream, событиями:
// {"delta":"часть"} по ходу ответа и последним — итог или {"error":"..."}.
// До первой части соединение не занято, и ошибки уходят с обычным кодом ответа.
type reply struct {
	w       http.ResponseWriter
	stream  bool
	started bool
}

func newReply(w http.ResponseWriter, r *http.Request) *reply {
	return &reply{w: w, stream: strings.Contains(r.Header.Get("Accept"), "text/event-stream")}
}

func (s *reply) event(v any) {
	if !s.started {
		s.started = true
		s.w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		s.w.Header().Set("Cache-Control", "no-store")
		s.w.Header().Set("X-Accel-Buffering", "no")
		s.w.WriteHeader(http.StatusOK)
	}
	data, _ := json.Marshal(v)
	fmt.Fprintf(s.w, "data: %s\n\n", data)
	_ = http.NewResponseController(s.w).Flush()
}

func (s *reply) delta(part string) {
	if s.stream {
		s.event(map[string]string{"delta": part})
	}
}

func (s *reply) done(v any) {
	if s.stream {
		s.event(v)
		return
	}
	httpx.JSON(s.w, http.StatusOK, v)
}

func (s *reply) fail(status int, msg string) {
	if s.started {
		s.event(map[string]string{"error": msg})
		return
	}
	httpx.Error(s.w, status, msg)
}

func (s *reply) internal(err error) {
	if s.started {
		log.Printf("internal error: %v", err)
		s.event(map[string]string{"error": "internal error"})
		return
	}
	httpx.Internal(s.w, err)
}
