package user

import (
	"context"
	"errors"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const (
	demoAdminEmail    = "admin@shop.test"
	demoAdminPassword = "admin12345" // из migrations/0002_demo.sql
)

// ReplaceDemoAdminPassword меняет пароль демо-администратора, если он всё ещё стандартный.
// Пароль, который администратор сменил сам, не трогаем.
func ReplaceDemoAdminPassword(ctx context.Context, pool *pgxpool.Pool, password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}
	var id int64
	var hash string
	err := pool.QueryRow(ctx, "SELECT id, password_hash FROM users WHERE email = $1", demoAdminEmail).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if password == demoAdminPassword || bcrypt.CompareHashAndPassword([]byte(hash), []byte(demoAdminPassword)) != nil {
		return nil
	}
	next, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	// token_version завершает сессии, открытые со стандартным паролем.
	if _, err = pool.Exec(ctx, "UPDATE users SET password_hash = $2, token_version = token_version + 1 WHERE id = $1 AND password_hash = $3", id, string(next), hash); err != nil {
		return err
	}
	log.Println("user: стандартный пароль admin@shop.test заменён на ADMIN_PASSWORD")
	return nil
}
