package httpx

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestValidEmail(t *testing.T) {
	for s, want := range map[string]bool{
		"anna@shop.ru":        true,
		"Анна <anna@shop.ru>": false,
		"<anna@shop.ru>":      false,
		"a@b.ru\r\nBcc: c@d":  false,
		"anna":                false,
		"":                    false,
	} {
		if got := ValidEmail(s); got != want {
			t.Errorf("ValidEmail(%q) = %v, ожидалось %v", s, got, want)
		}
	}
}

func TestInternalBadInput(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{&pgconn.PgError{Code: "22021"}, 400},
		{&pgconn.PgError{Code: "22003"}, 400},
		{&pgconn.PgError{Code: "42P01"}, 500},
		{errors.New("сбой"), 500},
	} {
		w := httptest.NewRecorder()
		Internal(w, tc.err)
		if w.Code != tc.want {
			t.Errorf("%v: код %d, ожидался %d", tc.err, w.Code, tc.want)
		}
	}
}
