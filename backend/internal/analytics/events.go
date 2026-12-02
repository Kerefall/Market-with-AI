package analytics

import (
	"net/http"
	"regexp"
	"shopai/internal/httpx"
)

var sessionPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ValidSession(value string) bool { return sessionPattern.MatchString(value) }

// Один этап учитывается один раз за день для анонимной сессии магазина.
func (h *Handler) Event(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ShopID  int64  `json:"shop_id"`
		Session string `json:"session_id"`
		Event   string `json:"event"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.ShopID < 1 || !ValidSession(in.Session) || (in.Event != "view" && in.Event != "cart" && in.Event != "checkout") {
		httpx.Error(w, 400, "invalid shop event")
		return
	}
	_, err := h.pool.Exec(r.Context(), "INSERT INTO shop_events(shop_id,session_id,event) SELECT id,$2::uuid,$3 FROM shops WHERE id=$1 AND status='approved' ON CONFLICT DO NOTHING", in.ShopID, in.Session, in.Event)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(204)
}
