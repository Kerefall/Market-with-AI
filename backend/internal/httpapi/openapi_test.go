package httpapi

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"shopai/internal/config"
	"shopai/internal/docs"
)

// specOperations читает из openapi.yaml пары «МЕТОД путь». Спецификация пишется блочным YAML:
// путь — два пробела отступа, метод — четыре.
func specOperations(t *testing.T) map[string]bool {
	t.Helper()
	pathRe := regexp.MustCompile(`^  (/\S*):\s*$`)
	methodRe := regexp.MustCompile(`^    (get|post|put|patch|delete):`)
	ops := map[string]bool{}
	inPaths, current := false, ""
	for _, line := range strings.Split(strings.ReplaceAll(string(docs.Spec), "\r\n", "\n"), "\n") {
		if line == "paths:" {
			inPaths = true
			continue
		}
		if !inPaths {
			continue
		}
		if line != "" && !strings.HasPrefix(line, " ") {
			break // следующий раздел верхнего уровня
		}
		if m := pathRe.FindStringSubmatch(line); m != nil {
			current = m[1]
		} else if m := methodRe.FindStringSubmatch(line); m != nil && current != "" {
			ops[strings.ToUpper(m[1])+" "+current] = true
		}
	}
	if len(ops) == 0 {
		t.Fatal("в openapi.yaml не найдено ни одного метода")
	}
	return ops
}

// Каждый маршрут API описан в спецификации, и в спецификации нет несуществующих маршрутов.
func TestOpenAPIMatchesRouter(t *testing.T) {
	// Демо-оплата включена, чтобы в роутере были все маршруты.
	router := NewRouter(nil, &config.Config{JWTSecret: "fixture-jwt-secret", CPPublicDemo: true, RateLimit: true})
	routes := map[string]bool{}
	err := chi.Walk(router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route == "/docs" || route == "/openapi.yaml" {
			return nil
		}
		routes[method+" "+strings.TrimSuffix(route, "/")] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	spec := specOperations(t)
	var missing, extra []string
	for op := range routes {
		if !spec[op] {
			missing = append(missing, op)
		}
	}
	for op := range spec {
		if !routes[op] {
			extra = append(extra, op)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Errorf("маршруты не описаны в internal/docs/openapi.yaml:\n  %s", strings.Join(missing, "\n  "))
	}
	if len(extra) > 0 {
		t.Errorf("в openapi.yaml описаны несуществующие маршруты:\n  %s", strings.Join(extra, "\n  "))
	}
}
