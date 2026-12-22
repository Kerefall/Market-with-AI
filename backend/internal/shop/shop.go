package shop

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/auth"
	"shopai/internal/httpx"
)

var ErrNoShop = errors.New("seller has no shop")

type Shop struct {
	Phone       string `json:"phone"`
	Email       string `json:"email"`
	LegalForm   string `json:"legal_form"`
	LegalName   string `json:"legal_name"`
	TaxID       string `json:"tax_id"`
	Address     string `json:"address"`
	BankAccount string `json:"bank_account"`

	ID             int64  `json:"id"`
	OwnerID        int64  `json:"owner_id"`
	Name           string `json:"name"`
	LogoURL        string `json:"logo_url"`
	HeroImageURL   string `json:"hero_image_url"`
	FooterImageURL string `json:"footer_image_url"`
	Description    string `json:"description"`
	Contacts       string `json:"contacts"`
	Status         string `json:"status"` // pending | approved | rejected
	// Причина отказа или блокировки, заполнена только в этих статусах.
	RejectionReason string    `json:"rejection_reason,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

const Cols = "id, owner_id, name, logo_url, description, contacts, status, created_at, phone, email, legal_form, legal_name, tax_id, address, bank_account, hero_image_url, footer_image_url, " +
	"CASE WHEN status IN ('rejected','blocked') THEN COALESCE((SELECT m.reason FROM moderation_records m WHERE m.shop_id=shops.id AND m.decision=shops.status ORDER BY m.id DESC LIMIT 1),'') ELSE '' END"

type scanner interface{ Scan(dest ...any) error }

func Scan(s scanner) (*Shop, error) {
	var sh Shop
	if err := s.Scan(&sh.ID, &sh.OwnerID, &sh.Name, &sh.LogoURL, &sh.Description, &sh.Contacts, &sh.Status, &sh.CreatedAt, &sh.Phone, &sh.Email, &sh.LegalForm, &sh.LegalName, &sh.TaxID, &sh.Address, &sh.BankAccount, &sh.HeroImageURL, &sh.FooterImageURL, &sh.RejectionReason); err != nil {
		return nil, err
	}
	return &sh, nil
}

func ShopIDByOwner(ctx context.Context, pool *pgxpool.Pool, ownerID int64) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, "SELECT id FROM shops WHERE owner_id = $1 ORDER BY id LIMIT 1", ownerID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNoShop
	}
	return id, err
}

// SellerShopID определяет магазин текущего селлера. При ошибке сам отвечает клиенту.
// Так обеспечивается правило ТЗ: селлер работает только со своим магазином.
func SellerShopID(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) (int64, bool) {
	claims := auth.FromContext(r.Context())
	if claims == nil {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized")
		return 0, false
	}
	id, err := ShopIDByOwner(r.Context(), pool, claims.UserID)
	if raw := r.Header.Get("X-Shop-ID"); raw != "" {
		selected, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || selected < 1 {
			httpx.Error(w, 403, "shop access denied")
			return 0, false
		}
		err = pool.QueryRow(r.Context(), "SELECT id FROM shops WHERE id=$1 AND owner_id=$2", selected, claims.UserID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, 403, "shop access denied")
			return 0, false
		}
	}
	if errors.Is(err, ErrNoShop) {
		httpx.Error(w, http.StatusConflict, "create a shop first")
		return 0, false
	}
	if err != nil {
		httpx.Internal(w, err)
		return 0, false
	}
	return id, true
}

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r.Context())
	var in struct {
		Phone          string `json:"phone"`
		Email          string `json:"email"`
		LegalForm      string `json:"legal_form"`
		LegalName      string `json:"legal_name"`
		TaxID          string `json:"tax_id"`
		Address        string `json:"address"`
		BankAccount    string `json:"bank_account"`
		Name           string `json:"name"`
		LogoURL        string `json:"logo_url"`
		HeroImageURL   string `json:"hero_image_url"`
		FooterImageURL string `json:"footer_image_url"`
		Description    string `json:"description"`
		Contacts       string `json:"contacts"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	sh, err := Scan(h.pool.QueryRow(r.Context(),
		`INSERT INTO shops (owner_id, name, logo_url, description, contacts, phone, email, legal_form, legal_name, tax_id, address, bank_account, hero_image_url, footer_image_url)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING `+Cols,
		claims.UserID, in.Name, in.LogoURL, in.Description, in.Contacts, in.Phone, in.Email, in.LegalForm, in.LegalName, in.TaxID, in.Address, in.BankAccount, in.HeroImageURL, in.FooterImageURL))
	if httpx.PgCode(err) == "23505" {
		httpx.Error(w, http.StatusConflict, "shop already exists")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, sh)
}

func (h *Handler) GetMine(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r.Context())
	var selected int64
	if raw := r.Header.Get("X-Shop-ID"); raw != "" {
		var err error
		selected, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || selected < 1 {
			httpx.Error(w, 403, "shop access denied")
			return
		}
	}
	sh, err := Scan(h.pool.QueryRow(r.Context(), "SELECT "+Cols+" FROM shops WHERE owner_id = $1 AND ($2=0 OR id=$2) ORDER BY id LIMIT 1", claims.UserID, selected))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "shop not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sh)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	shopID, ok := SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	var in struct {
		Phone          *string `json:"phone"`
		Email          *string `json:"email"`
		LegalForm      *string `json:"legal_form"`
		LegalName      *string `json:"legal_name"`
		TaxID          *string `json:"tax_id"`
		Address        *string `json:"address"`
		BankAccount    *string `json:"bank_account"`
		Name           *string `json:"name"`
		LogoURL        *string `json:"logo_url"`
		HeroImageURL   *string `json:"hero_image_url"`
		FooterImageURL *string `json:"footer_image_url"`
		Description    *string `json:"description"`
		Contacts       *string `json:"contacts"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			httpx.Error(w, http.StatusBadRequest, "name must not be empty")
			return
		}
		in.Name = &n
	}
	sh, err := Scan(h.pool.QueryRow(r.Context(),
		`UPDATE shops SET
		   name        = COALESCE($2, name),
		   logo_url    = COALESCE($3, logo_url),
		   description = COALESCE($4, description),
		   contacts    = COALESCE($5, contacts),
		   phone = COALESCE($6, phone),
		   email = COALESCE($7, email),
		   legal_form = COALESCE($8, legal_form),
		   legal_name = COALESCE($9, legal_name),
		   tax_id = COALESCE($10, tax_id),
		   address = COALESCE($11, address),
		   bank_account = COALESCE($12, bank_account),
		   hero_image_url = COALESCE($13, hero_image_url),
		   footer_image_url = COALESCE($14, footer_image_url)
		 WHERE id = $1 RETURNING `+Cols,
		shopID, in.Name, in.LogoURL, in.Description, in.Contacts, in.Phone, in.Email, in.LegalForm, in.LegalName, in.TaxID, in.Address, in.BankAccount, in.HeroImageURL, in.FooterImageURL))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusConflict, "create a shop first")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sh)
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	rows, err := h.pool.Query(r.Context(), "SELECT "+Cols+" FROM shops WHERE owner_id=$1 ORDER BY id", auth.FromContext(r.Context()).UserID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []*Shop{}
	for rows.Next() {
		s, e := Scan(rows)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		items = append(items, s)
	}
	if err = rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, items)
}

// Public — страница магазина для покупателей (только одобренные магазины).
func (h *Handler) Public(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	sh, err := Scan(h.pool.QueryRow(r.Context(), "SELECT "+Cols+" FROM shops WHERE id = $1 AND status = 'approved'", id))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "shop not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"id": sh.ID, "name": sh.Name, "logo_url": sh.LogoURL,
		"hero_image_url": sh.HeroImageURL, "footer_image_url": sh.FooterImageURL,
		"description": sh.Description, "contacts": sh.Contacts,
		"phone": sh.Phone, "email": sh.Email, "address": sh.Address, "status": sh.Status,
	})
}
