package user

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"shopai/internal/auth"
	"shopai/internal/httpx"
	"shopai/internal/notify"
)

var (
	ErrInvalidResetToken = errors.New("invalid or expired reset token")
	ErrWrongPassword     = errors.New("current password is incorrect")
)

const resetTokenTTL = time.Hour

func validatePassword(p string) error {
	if len(p) > 72 {
		return errors.Join(ErrInvalidInput, errors.New("password is too long"))
	}
	if len(p) < 8 {
		return errors.Join(ErrInvalidInput, errors.New("password must be at least 8 characters"))
	}
	return nil
}

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ForgotPassword отправляет ссылку восстановления, если такой пользователь есть.
// Ответ API одинаковый в любом случае, чтобы по нему нельзя было проверить, зарегистрирован ли email.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.repo.GetByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if u.IsBlocked {
		return nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)

	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "DELETE FROM password_reset_tokens WHERE user_id = $1 AND expires_at <= now()", u.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO password_reset_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, now() + make_interval(secs => $3))",
		hashResetToken(token), u.ID, resetTokenTTL.Seconds()); err != nil {
		return err
	}
	subject, body := notify.PasswordReset(token)
	if err = notify.Enqueue(ctx, tx, u.Email, subject, body); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ResetPassword задаёт новый пароль по одноразовому токену и завершает все сессии пользователя.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}
	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var userID int64
	err = tx.QueryRow(ctx, "SELECT user_id FROM password_reset_tokens WHERE token_hash = $1 AND expires_at > now() FOR UPDATE",
		hashResetToken(strings.TrimSpace(token))).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidResetToken
	}
	if err != nil {
		return err
	}
	if err = s.setPassword(ctx, tx, userID, password); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ChangePassword меняет пароль по текущему и возвращает новый токен: старые, в том числе текущий, перестают действовать.
func (s *Service) ChangePassword(ctx context.Context, userID int64, current, password string) (string, *User, error) {
	u, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return "", nil, ErrWrongPassword
	}
	if err := validatePassword(password); err != nil {
		return "", nil, err
	}
	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback(ctx)
	if err = s.setPassword(ctx, tx, userID, password); err != nil {
		return "", nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", nil, err
	}
	u, err = s.repo.GetByID(ctx, userID)
	if err != nil {
		return "", nil, err
	}
	token, err := auth.Sign(s.jwtSecret, u.ID, u.Role, u.TokenVersion, s.tokenTTL)
	return token, u, err
}

// setPassword меняет хеш, увеличивает token_version (старые JWT недействительны),
// удаляет ссылки восстановления и ставит в очередь письмо «Пароль изменён».
func (s *Service) setPassword(ctx context.Context, tx pgx.Tx, userID int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var email string
	if err = tx.QueryRow(ctx, "UPDATE users SET password_hash = $2, token_version = token_version + 1 WHERE id = $1 RETURNING email",
		userID, string(hash)).Scan(&email); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM password_reset_tokens WHERE user_id = $1", userID); err != nil {
		return err
	}
	subject, body := notify.PasswordChanged()
	return notify.Enqueue(ctx, tx, email, subject, body)
}

// --- HTTP ---

// ForgotPassword: POST /api/auth/password/forgot {"email"} — всегда 202.
func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if err := h.svc.ForgotPassword(r.Context(), in.Email); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "if the email is registered, a reset link has been sent"})
}

// ResetPassword: POST /api/auth/password/reset {"token","password"}.
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	err := h.svc.ResetPassword(r.Context(), in.Token, in.Password)
	switch {
	case errors.Is(err, ErrInvalidResetToken):
		httpx.Error(w, http.StatusBadRequest, err.Error())
	case err != nil:
		h.fail(w, err)
	default:
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "password changed"})
	}
}

// ChangePassword: POST /api/me/password {"current_password","new_password"} → {"token","user"}.
// Неверный текущий пароль — 400, а не 401, чтобы не разлогинивать пользователя из-за опечатки.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	token, u, err := h.svc.ChangePassword(r.Context(), auth.FromContext(r.Context()).UserID, in.Current, in.New)
	if errors.Is(err, ErrWrongPassword) {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"token": token, "user": u})
}

// RevokeSessions: POST /api/me/sessions/revoke — завершает все сеансы пользователя, включая текущий.
func (h *Handler) RevokeSessions(w http.ResponseWriter, r *http.Request) {
	if _, err := h.svc.repo.pool.Exec(r.Context(), "UPDATE users SET token_version = token_version + 1 WHERE id = $1", auth.FromContext(r.Context()).UserID); err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
