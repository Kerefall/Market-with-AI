package user

import (
	"net/http"
	"net/mail"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"strings"
)

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Phone = strings.TrimSpace(in.Phone)
	address, err := mail.ParseAddress(in.Email)
	if err != nil || address.Address != in.Email || len([]rune(in.DisplayName)) > 100 || len(in.Phone) > 25 {
		httpx.Error(w, 400, "invalid profile fields")
		return
	}
	id := auth.FromContext(r.Context()).UserID
	_, err = h.svc.repo.pool.Exec(r.Context(), "UPDATE users SET display_name=$2,email=$3,phone=$4 WHERE id=$1", id, in.DisplayName, in.Email, in.Phone)
	if httpx.PgCode(err) == "23505" {
		httpx.Error(w, 409, "email already registered")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	u, err := h.svc.Me(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, 200, u)
}

func (h *Handler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Role      string `json:"role"`
		IsBlocked bool   `json:"is_blocked"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Role != RoleAdmin && in.Role != RoleSeller && in.Role != RoleBuyer {
		httpx.Error(w, 400, "invalid role")
		return
	}
	if id == auth.FromContext(r.Context()).UserID {
		httpx.Error(w, 409, "cannot change your own access")
		return
	}
	tx, err := h.svc.repo.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		httpx.Internal(w, err)
		return
	}
	var oldRole string
	err = tx.QueryRow(r.Context(), "SELECT r.name FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=$1", id).Scan(&oldRole)
	if err != nil {
		httpx.Error(w, 404, "user not found")
		return
	}
	if oldRole == RoleAdmin && (in.Role != RoleAdmin || in.IsBlocked) {
		var others int
		err = tx.QueryRow(r.Context(), "SELECT count(*) FROM users u JOIN roles r ON r.id=u.role_id WHERE r.name='admin' AND NOT u.is_blocked AND u.id<>$1", id).Scan(&others)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if others == 0 {
			httpx.Error(w, 409, "last administrator cannot be disabled")
			return
		}
	}
	_, err = tx.Exec(r.Context(), "UPDATE users SET role_id=(SELECT id FROM roles WHERE name=$2),is_blocked=$3 WHERE id=$1", id, in.Role, in.IsBlocked)
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	u, err := h.svc.Me(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, 200, u)
}
