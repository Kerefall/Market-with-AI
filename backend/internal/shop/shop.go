package shop

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/auth"
	"shopai/internal/httpx"
)

// PublicSQL — условие «магазин виден покупателям» для таблицы shops с псевдонимом s.
const PublicSQL = "s.status = 'approved' AND seller_active(s.owner_id)"

// PublicProductSQL — условие «товар виден покупателям» для products p JOIN shops s.
const PublicProductSQL = "p.deleted_at IS NULL AND p.status = 'published' AND NOT p.is_hidden AND " + PublicSQL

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
	// Правки одобренного магазина, которые ещё не видел администратор, и причина отказа по прошлым правкам.
	PendingChanges map[string]string `json:"pending_changes,omitempty"`
	ChangesReason  string            `json:"changes_reason,omitempty"`
	ContentVersion int               `json:"content_version"`
}

const Cols = "id, owner_id, name, logo_url, description, contacts, status, created_at, phone, email, legal_form, legal_name, tax_id, address, bank_account, hero_image_url, footer_image_url, " +
	"CASE WHEN status IN ('rejected','blocked') THEN COALESCE((SELECT m.reason FROM moderation_records m WHERE m.shop_id=shops.id AND m.decision=shops.status ORDER BY m.id DESC LIMIT 1),'') ELSE '' END, pending_changes, changes_reason, content_version"

type scanner interface{ Scan(dest ...any) error }

func Scan(s scanner) (*Shop, error) {
	var sh Shop
	if err := s.Scan(&sh.ID, &sh.OwnerID, &sh.Name, &sh.LogoURL, &sh.Description, &sh.Contacts, &sh.Status, &sh.CreatedAt, &sh.Phone, &sh.Email, &sh.LegalForm, &sh.LegalName, &sh.TaxID, &sh.Address, &sh.BankAccount, &sh.HeroImageURL, &sh.FooterImageURL, &sh.RejectionReason, &sh.PendingChanges, &sh.ChangesReason, &sh.ContentVersion); err != nil {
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

type input struct {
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

// ValidImageURL: картинки только с нашего сайта. Файл на чужом сервере можно подменить после модерации,
// и он видит адреса всех посетителей.
func ValidImageURL(u string) bool {
	return u == "" || (strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.ContainsAny(u, "\\ \t\r\n") && len(u) <= 300)
}

// validate проверяет поля; old — текущие значения: прежние ссылки на картинки можно сохранять.
func (in *input) validate(old *Shop) string {
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return "name must not be empty"
		}
		in.Name = &n
	}
	for _, f := range []struct {
		v   *string
		max int
	}{{in.Name, 100}, {in.Description, 5000}, {in.Contacts, 500}, {in.Phone, 50}, {in.Email, 254}, {in.LegalForm, 100},
		{in.LegalName, 300}, {in.TaxID, 20}, {in.Address, 500}, {in.BankAccount, 100}} {
		if f.v != nil && utf8.RuneCountInString(*f.v) > f.max {
			return "shop fields are too long"
		}
	}
	for _, f := range []struct {
		v    *string
		prev string
	}{{in.LogoURL, old.LogoURL}, {in.HeroImageURL, old.HeroImageURL}, {in.FooterImageURL, old.FooterImageURL}} {
		if f.v != nil && *f.v != f.prev && !ValidImageURL(*f.v) {
			return "image must be uploaded to the site"
		}
	}
	return ""
}

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	claims := auth.FromContext(r.Context())
	var in input
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	if msg := in.validate(&Shop{}); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	sh, err := Scan(h.pool.QueryRow(r.Context(),
		`INSERT INTO shops (owner_id, name, logo_url, description, contacts, phone, email, legal_form, legal_name, tax_id, address, bank_account, hero_image_url, footer_image_url)
		 VALUES ($1, $2, COALESCE($3,''), COALESCE($4,''), COALESCE($5,''), COALESCE($6,''), COALESCE($7,''), COALESCE($8,''), COALESCE($9,''), COALESCE($10,''), COALESCE($11,''), COALESCE($12,''), COALESCE($13,''), COALESCE($14,'')) RETURNING `+Cols,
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
	var in input
	if !httpx.Decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	old, err := Scan(tx.QueryRow(ctx, "SELECT "+Cols+" FROM shops WHERE id = $1 FOR UPDATE", shopID))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusConflict, "create a shop first")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if msg := in.validate(old); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	// Всё, что видят покупатели. У одобренного магазина такие правки ждут проверки, а на витрине остаётся прежняя версия.
	changed := false
	pending := maps.Clone(old.PendingChanges)
	for _, f := range []struct {
		key  string
		v    **string
		live string
	}{{"name", &in.Name, old.Name}, {"logo_url", &in.LogoURL, old.LogoURL}, {"hero_image_url", &in.HeroImageURL, old.HeroImageURL},
		{"footer_image_url", &in.FooterImageURL, old.FooterImageURL}, {"description", &in.Description, old.Description},
		{"contacts", &in.Contacts, old.Contacts}, {"phone", &in.Phone, old.Phone}, {"email", &in.Email, old.Email}, {"address", &in.Address, old.Address}} {
		if *f.v == nil {
			continue
		}
		if old.Status != "approved" {
			changed = changed || **f.v != f.live
			continue
		}
		waiting, was := pending[f.key]
		switch {
		case **f.v == f.live:
			changed = changed || was
			delete(pending, f.key)
		case !was || waiting != **f.v:
			changed = true
			if pending == nil {
				pending = map[string]string{}
			}
			pending[f.key] = **f.v
		}
		*f.v = nil
	}
	var changes any
	if len(pending) > 0 {
		changes = pending
	}
	sh, err := Scan(tx.QueryRow(ctx,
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
		   footer_image_url = COALESCE($14, footer_image_url),
		   pending_changes = $15,
		   changes_reason = CASE WHEN $16 THEN '' ELSE changes_reason END,
		   content_version = content_version + CASE WHEN $16 THEN 1 ELSE 0 END,
		   -- Исправленный после отказа магазин снова отправляется на проверку; блокировку снимает только администратор.
		   status = CASE WHEN status = 'rejected' THEN 'pending' ELSE status END
		 WHERE id = $1 RETURNING `+Cols,
		shopID, in.Name, in.LogoURL, in.Description, in.Contacts, in.Phone, in.Email, in.LegalForm, in.LegalName, in.TaxID, in.Address, in.BankAccount, in.HeroImageURL, in.FooterImageURL, changes, changed))
	if err == nil {
		err = tx.Commit(ctx)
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

// PublicList: GET /api/catalog/shops — магазины, в которых покупателю есть что посмотреть.
func (h *Handler) PublicList(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	rows, err := h.pool.Query(r.Context(), `SELECT s.id, s.name, s.description, s.logo_url, count(*)::int,
			COALESCE((SELECT i.url FROM product_images i JOIN products ip ON ip.id = i.product_id
				WHERE ip.shop_id = s.id AND ip.deleted_at IS NULL AND ip.status = 'published' AND NOT ip.is_hidden
				ORDER BY ip.id, i.sort_order, i.id LIMIT 1), '')
		FROM shops s JOIN products p ON p.shop_id = s.id
		WHERE `+PublicProductSQL+` GROUP BY s.id ORDER BY s.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	type item struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		LogoURL     string `json:"logo_url"`
		Products    int    `json:"products_count"`
		ImageURL    string `json:"image_url"`
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}

// Public — страница магазина для покупателей (только одобренные магазины).
func (h *Handler) Public(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	sh, err := Scan(h.pool.QueryRow(r.Context(), "SELECT "+Cols+" FROM shops WHERE id = $1 AND status = 'approved' AND seller_active(owner_id)", id))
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
