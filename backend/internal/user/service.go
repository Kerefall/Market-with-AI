package user

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"shopai/internal/auth"
	"shopai/internal/httpx"
)

var (
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidCredentials = errors.New("invalid email or password")
)

var absentHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("absent user"), bcrypt.DefaultCost)
	return h
})

type Service struct {
	repo      *Repository
	jwtSecret string
	tokenTTL  time.Duration
}

func NewService(repo *Repository, jwtSecret string) *Service {
	return &Service{repo: repo, jwtSecret: jwtSecret, tokenTTL: 24 * time.Hour}
}

// Публичная регистрация доступна покупателям и продавцам.
func (s *Service) Register(ctx context.Context, email, password string, requestedRole ...string) (*User, error) {
	role := RoleSeller
	if len(requestedRole) > 0 && requestedRole[0] != "" {
		role = requestedRole[0]
	}
	if role != RoleSeller && role != RoleBuyer {
		return nil, errors.Join(ErrInvalidInput, errors.New("invalid registration role"))
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if !httpx.ValidEmail(email) {
		return nil, errors.Join(ErrInvalidInput, errors.New("bad email"))
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, email, string(hash), role)
}

func (s *Service) Login(ctx context.Context, email, password string) (string, *User, error) {
	u, err := s.repo.GetByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			// Тратим столько же времени, сколько на настоящую проверку: по скорости ответа не узнать, есть ли аккаунт.
			_ = bcrypt.CompareHashAndPassword(absentHash(), []byte(password))
			return "", nil, ErrInvalidCredentials
		}
		return "", nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return "", nil, ErrInvalidCredentials
	}
	if u.IsBlocked {
		return "", nil, ErrInvalidCredentials
	}
	token, err := auth.Sign(s.jwtSecret, u.ID, u.Role, u.TokenVersion, s.tokenTTL)
	if err != nil {
		return "", nil, err
	}
	return token, u, nil
}

func (s *Service) Me(ctx context.Context, id int64) (*User, error) { return s.repo.GetByID(ctx, id) }

func (s *Service) List(ctx context.Context, limit, offset int) ([]User, error) {
	return s.repo.List(ctx, limit, offset)
}
