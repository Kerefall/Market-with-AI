package user

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/notify"
	"strings"
)

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Phone       string `json:"phone"`
		// Нужен только при смене email: иначе чужая открытая сессия забирала бы аккаунт через восстановление пароля.
		CurrentPassword string `json:"current_password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Phone = strings.TrimSpace(in.Phone)
	if !httpx.ValidEmail(in.Email) || len([]rune(in.DisplayName)) > 100 || len(in.Phone) > 25 {
		httpx.Error(w, 400, "invalid profile fields")
		return
	}
	id := auth.FromContext(r.Context()).UserID
	token, u, err := h.svc.updateProfile(r.Context(), id, in.DisplayName, in.Email, in.Phone, in.CurrentPassword)
	if errors.Is(err, ErrWrongPassword) {
		httpx.Error(w, 400, err.Error())
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, 200, struct {
		*User
		Token string `json:"token,omitempty"`
	}{u, token})
}

// updateProfile сохраняет профиль. Смена email завершает прежние сессии, поэтому возвращается новый токен.
func (s *Service) updateProfile(ctx context.Context, id int64, name, email, phone, password string) (string, *User, error) {
	old, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	changed := old.Email != email
	if changed && bcrypt.CompareHashAndPassword([]byte(old.PasswordHash), []byte(password)) != nil {
		return "", nil, ErrWrongPassword
	}
	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "UPDATE users SET display_name=$2,email=$3,phone=$4,token_version=token_version+CASE WHEN $5 THEN 1 ELSE 0 END WHERE id=$1", id, name, email, phone, changed)
	if httpx.PgCode(err) == "23505" {
		return "", nil, ErrEmailTaken
	}
	if err != nil {
		return "", nil, err
	}
	if changed {
		// Старые ссылки восстановления пришли на прежний адрес.
		if _, err = tx.Exec(ctx, "DELETE FROM password_reset_tokens WHERE user_id=$1", id); err != nil {
			return "", nil, err
		}
		subject, body := notify.EmailChanged(email)
		if err = notify.Enqueue(ctx, tx, old.Email, subject, body); err != nil {
			return "", nil, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return "", nil, err
	}
	u, err := s.repo.GetByID(ctx, id)
	if err != nil || !changed {
		return "", u, err
	}
	token, err := auth.Sign(s.jwtSecret, u.ID, u.Role, u.TokenVersion, s.tokenTTL)
	return token, u, err
}

func (h *Handler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		// Поле, которого нет в запросе, не меняется.
		Role      *string `json:"role"`
		IsBlocked *bool   `json:"is_blocked"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Role != nil && *in.Role != RoleAdmin && *in.Role != RoleSeller && *in.Role != RoleBuyer {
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
	var oldBlocked bool
	err = tx.QueryRow(r.Context(), "SELECT r.name,u.is_blocked FROM users u JOIN roles r ON r.id=u.role_id WHERE u.id=$1", id).Scan(&oldRole, &oldBlocked)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "user not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	role, blocked := oldRole, oldBlocked
	if in.Role != nil {
		role = *in.Role
	}
	if in.IsBlocked != nil {
		blocked = *in.IsBlocked
	}
	if oldRole == RoleAdmin && (role != RoleAdmin || blocked) {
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
	if role != oldRole || blocked != oldBlocked {
		// Прежние сессии завершаются насовсем: после разблокировки нужно войти заново.
		_, err = tx.Exec(r.Context(), "UPDATE users SET role_id=(SELECT id FROM roles WHERE name=$2),is_blocked=$3,token_version=token_version+1 WHERE id=$1", id, role, blocked)
		decision := "role_" + role
		if blocked != oldBlocked {
			decision = map[bool]string{true: "blocked", false: "unblocked"}[blocked]
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), "INSERT INTO moderation_records (user_id, moderator_id, decision, reason) VALUES ($1, $2, $3, '')", id, auth.FromContext(r.Context()).UserID, decision)
		}
	}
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
