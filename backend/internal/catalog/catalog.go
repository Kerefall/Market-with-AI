package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/httpx"
	"shopai/internal/shop"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

type Image struct {
	URL       string `json:"url"`
	SortOrder int    `json:"sort_order"`
}

type Attribute struct {
	Group string `json:"group"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type Product struct {
	VariantRows []Variant `json:"variant_rows"`
	SKU         string    `json:"sku"`
	Brand       string    `json:"brand"`
	Details     string    `json:"details"`
	Tags        string    `json:"tags"`
	Variants    string    `json:"variants"`

	ID            int64   `json:"id"`
	ShopID        int64   `json:"shop_id"`
	CategoryID    *int64  `json:"category_id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Price         float64 `json:"price"`
	OriginalPrice float64 `json:"original_price,omitempty"`
	// Себестоимость заполняется только в ответах кабинета продавца (см. loadCosts).
	Cost   *float64 `json:"cost,omitempty"`
	Stock  int      `json:"stock"`
	Status string   `json:"status"` // pending | published | rejected
	// Причина отказа модератора, заполнена только у отклонённого товара.
	RejectionReason string      `json:"rejection_reason,omitempty"`
	IsHidden        bool        `json:"is_hidden"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	Images          []Image     `json:"images"`
	Attributes      []Attribute `json:"attributes"`
}

const productCols = "p.id, p.shop_id, p.category_id, p.name, p.description, p.price::float8, p.stock, p.status, p.is_hidden, p.created_at, p.updated_at, p.sku, p.brand, p.details, p.tags, p.variants, p.variant_rows, " +
	"CASE WHEN p.status='rejected' THEN COALESCE((SELECT m.reason FROM moderation_records m WHERE m.product_id=p.id AND m.decision=p.status ORDER BY m.id DESC LIMIT 1),'') ELSE '' END"

type scanner interface{ Scan(dest ...any) error }

func scanProduct(s scanner) (*Product, error) {
	var p Product
	err := s.Scan(&p.ID, &p.ShopID, &p.CategoryID, &p.Name, &p.Description, &p.Price,
		&p.Stock, &p.Status, &p.IsHidden, &p.CreatedAt, &p.UpdatedAt, &p.SKU, &p.Brand, &p.Details, &p.Tags, &p.Variants, &p.VariantRows, &p.RejectionReason)
	if err != nil {
		return nil, err
	}
	p.Images = []Image{}
	p.Attributes = []Attribute{}
	return &p, nil
}

// loadExtras подгружает фото и характеристики для списка товаров двумя запросами.
func (h *Handler) loadExtras(ctx context.Context, items []*Product) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int64, len(items))
	idx := make(map[int64]*Product, len(items))
	for i, p := range items {
		ids[i] = p.ID
		idx[p.ID] = p
	}

	rows, err := h.pool.Query(ctx,
		`SELECT product_id, url, sort_order FROM product_images
		 WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid int64
		var im Image
		if err := rows.Scan(&pid, &im.URL, &im.SortOrder); err != nil {
			rows.Close()
			return err
		}
		idx[pid].Images = append(idx[pid].Images, im)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	rows, err = h.pool.Query(ctx,
		`SELECT product_id, name, value, group_name FROM product_attributes
		 WHERE product_id = ANY($1) ORDER BY product_id, id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid int64
		var a Attribute
		if err := rows.Scan(&pid, &a.Name, &a.Value, &a.Group); err != nil {
			rows.Close()
			return err
		}
		idx[pid].Attributes = append(idx[pid].Attributes, a)
	}
	rows.Close()
	return rows.Err()
}

func (h *Handler) one(ctx context.Context, where string, args ...any) (*Product, error) {
	p, err := scanProduct(h.pool.QueryRow(ctx,
		"SELECT "+productCols+" FROM products p JOIN shops s ON s.id = p.shop_id WHERE "+where, args...))
	if err != nil {
		return nil, err
	}
	if err := h.loadExtras(ctx, []*Product{p}); err != nil {
		return nil, err
	}
	return p, nil
}

func (h *Handler) own(ctx context.Context, shopID, id int64) (*Product, error) {
	p, err := h.one(ctx, "p.id = $1 AND p.shop_id = $2 AND p.deleted_at IS NULL", id, shopID)
	if err != nil {
		return nil, err
	}
	return p, h.loadCosts(ctx, []*Product{p})
}

// ---------- Селлер ----------

const (
	maxPrice = 1_000_000_000
	maxStock = 1_000_000
)

type productInput struct {
	VariantRows *[]Variant `json:"variant_rows"`
	Status      *string    `json:"status"`
	SKU         *string    `json:"sku"`
	Brand       *string    `json:"brand"`
	Details     *string    `json:"details"`
	Tags        *string    `json:"tags"`
	Variants    *string    `json:"variants"`

	CategoryID  *int64       `json:"category_id"`
	Name        *string      `json:"name"`
	Description *string      `json:"description"`
	Price       *float64     `json:"price"`
	Stock       *int         `json:"stock"`
	Cost        optionalCost `json:"cost"`
	// StockWas — остаток, который видел продавец: меняем на разницу, чтобы не потерять продажи за время правки.
	StockWas *int `json:"stock_was"`

	Images     *[]string    `json:"images"`     // nil = не менять
	Attributes *[]Attribute `json:"attributes"` // nil = не менять
}

func (in *productInput) validate() string {
	if in.VariantRows != nil {
		if msg := validateVariants(*in.VariantRows); msg != "" {
			return msg
		}
		if len(*in.VariantRows) > 0 {
			price, stock := VariantTotals(*in.VariantRows)
			in.Price = &price
			in.Stock = &stock
		}
	}

	if in.Status != nil && *in.Status != "draft" && *in.Status != "pending" {
		return "status must be draft or pending"
	}
	if in.SKU != nil {
		value := strings.TrimSpace(*in.SKU)
		in.SKU = &value
	}

	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return "name must not be empty"
		}
		if len([]rune(n)) > 200 {
			return "name must be at most 200 characters"
		}
		in.Name = &n
	}
	if in.Price != nil && (*in.Price < 0 || *in.Price > maxPrice) {
		return "price must be between 0 and 1000000000"
	}
	if c := in.Cost.Value; c != nil && (*c < 0 || *c > maxPrice) {
		return "cost must be between 0 and 1000000000"
	}
	if in.Stock != nil && (*in.Stock < 0 || *in.Stock > maxStock) {
		return "stock must be between 0 and 1000000"
	}
	if in.Images != nil {
		if len(*in.Images) > 5 {
			return "at most 5 images per product"
		}
		for _, u := range *in.Images {
			if strings.TrimSpace(u) == "" {
				return "image url must not be empty"
			}
		}
	}
	if in.Attributes != nil {
		if len(*in.Attributes) > 100 {
			return "at most 100 attributes per product"
		}
		for _, a := range *in.Attributes {
			if strings.TrimSpace(a.Name) == "" {
				return "attribute name must not be empty"
			}
			if tooLong(a.Name, 100) || tooLong(a.Value, 1000) || tooLong(a.Group, 100) {
				return "product fields are too long"
			}
		}
	}
	for _, f := range []struct {
		v   *string
		max int
	}{{in.Description, 5000}, {in.Details, 20000}, {in.Brand, 200}, {in.Tags, 1000}, {in.Variants, 2000}, {in.SKU, 100}} {
		if f.v != nil && tooLong(*f.v, f.max) {
			return "product fields are too long"
		}
	}
	return ""
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }

// checkImages: новые фото — только загруженные на сайт; уже сохранённые прежние ссылки допустимы.
func (in *productInput) checkImages(old []string) bool {
	if in.Images == nil {
		return true
	}
	for _, u := range *in.Images {
		if !shop.ValidImageURL(u) && !slices.Contains(old, u) {
			return false
		}
	}
	return true
}

// content — всё, что видят покупатели и проверяет модератор.
type content struct {
	name, description, brand, details, tags, variants string
	categoryID                                        *int64
	images                                            []string
	attributes                                        []Attribute
	variantRows                                       []Variant
}

// needsReview сообщает, меняет ли правка то, что проверял модератор. Цена, остаток, артикул,
// крайние пробелы и порядок фото и характеристик проверки не требуют.
func (in *productInput) needsReview(old content) bool {
	for _, f := range []struct {
		v   *string
		old string
	}{{in.Name, old.name}, {in.Description, old.description}, {in.Brand, old.brand}, {in.Details, old.details}, {in.Tags, old.tags}, {in.Variants, old.variants}} {
		if f.v != nil && strings.TrimSpace(*f.v) != strings.TrimSpace(f.old) {
			return true
		}
	}
	if in.CategoryID != nil && (old.categoryID == nil || *in.CategoryID != *old.categoryID) {
		return true
	}
	same := func(a, b []string) bool {
		a, b = slices.Clone(a), slices.Clone(b)
		slices.Sort(a)
		slices.Sort(b)
		return slices.Equal(a, b)
	}
	if in.Images != nil && !same(*in.Images, old.images) {
		return true
	}
	if in.Attributes != nil && !same(attributeKeys(*in.Attributes), attributeKeys(old.attributes)) {
		return true
	}
	return in.VariantRows != nil && !same(variantKeys(*in.VariantRows), variantKeys(old.variantRows))
}

func attributeKeys(items []Attribute) []string {
	out := []string{}
	for _, a := range items {
		group := strings.TrimSpace(a.Group)
		if group == "" {
			group = "Обязательные" // так форма продавца показывает характеристики без группы
		}
		out = append(out, strings.TrimSpace(a.Name)+"\x00"+strings.TrimSpace(a.Value)+"\x00"+group)
	}
	return out
}

func variantKeys(items []Variant) []string {
	out := []string{}
	for _, v := range items {
		out = append(out, strings.TrimSpace(v.Color)+"\x00"+strings.TrimSpace(v.Size))
	}
	return out
}

// mergeStock применяет изменение остатка к текущему значению из базы.
// Без stock_was остаток задаётся как есть.
func (in *productInput) mergeStock(stock int, rows []Variant) string {
	if in.VariantRows != nil && len(*in.VariantRows) > 0 {
		current := map[string]int{}
		for _, v := range rows {
			current[v.ID] = v.Stock
		}
		next := slices.Clone(*in.VariantRows)
		for i := range next {
			if have, ok := current[next[i].ID]; ok && next[i].StockWas != nil {
				next[i].Stock += have - *next[i].StockWas
			}
			next[i].StockWas = nil
			if next[i].Stock < 0 {
				return "stock changed while editing"
			}
		}
		price, total := VariantTotals(next)
		in.VariantRows, in.Price, in.Stock = &next, &price, &total
		return ""
	}
	if in.VariantRows == nil && len(rows) > 0 {
		// Цена и остаток товара с вариантами складываются из вариантов.
		in.Price, in.Stock = nil, nil
		return ""
	}
	if in.Stock != nil && in.StockWas != nil {
		next := *in.Stock + stock - *in.StockWas
		if next < 0 {
			return "stock changed while editing"
		}
		in.Stock = &next
	}
	return ""
}

func replaceExtras(ctx context.Context, tx pgx.Tx, id int64, in *productInput) error {
	if in.VariantRows != nil {
		ids := []string{}
		for _, v := range *in.VariantRows {
			ids = append(ids, v.ID)
		}
		if len(ids) == 0 {
			ids = append(ids, "")
		}
		var active bool
		err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM order_items oi JOIN orders o ON o.id=oi.order_id WHERE oi.product_id=$1 AND NOT(oi.variant_id=ANY($2)) AND o.status NOT IN ('cancelled','delivered'))", id, ids).Scan(&active)
		if err != nil {
			return err
		}
		if active {
			return errors.New("variant has active orders")
		}
		if _, err = tx.Exec(ctx, "UPDATE products SET variant_rows=$2 WHERE id=$1", id, *in.VariantRows); err != nil {
			return err
		}
	}

	if in.Images != nil {
		if _, err := tx.Exec(ctx, "DELETE FROM product_images WHERE product_id = $1", id); err != nil {
			return err
		}
		for i, u := range *in.Images {
			if _, err := tx.Exec(ctx,
				"INSERT INTO product_images (product_id, url, sort_order) VALUES ($1, $2, $3)", id, u, i); err != nil {
				return err
			}
		}
	}
	if in.Attributes != nil {
		if _, err := tx.Exec(ctx, "DELETE FROM product_attributes WHERE product_id = $1", id); err != nil {
			return err
		}
		for _, a := range *in.Attributes {
			if _, err := tx.Exec(ctx,
				"INSERT INTO product_attributes (product_id, name, value, group_name) VALUES ($1, $2, $3, $4)", id, a.Name, a.Value, a.Group); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	var in productInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Name == nil || in.Price == nil {
		httpx.Error(w, http.StatusBadRequest, "name and price are required")
		return
	}
	if msg := in.validate(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	if !in.checkImages(nil) {
		httpx.Error(w, http.StatusBadRequest, "image must be uploaded to the site")
		return
	}
	in.mergeStock(0, nil)
	stock := 0
	if in.Stock != nil {
		stock = *in.Stock
	}
	desc := ""
	if in.Description != nil {
		desc = *in.Description
	}

	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO products (shop_id, category_id, name, description, price, stock, sku, brand, details, tags, variants, status, cost)
 VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7,''), COALESCE($8,''), COALESCE($9,''), COALESCE($10,''), COALESCE($11,''), COALESCE($12,'pending'), $13) RETURNING id`,
		shopID, in.CategoryID, *in.Name, desc, *in.Price, stock, in.SKU, in.Brand, in.Details, in.Tags, in.Variants, in.Status, in.Cost.Value).Scan(&id)
	if httpx.PgCode(err) == "23505" {
		httpx.Error(w, http.StatusConflict, "sku already exists")
		return
	}
	if httpx.PgCode(err) == "23503" {
		httpx.Error(w, http.StatusBadRequest, "unknown category")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := replaceExtras(ctx, tx, id, &in); err != nil {
		if err.Error() == "variant has active orders" {
			httpx.Error(w, 409, err.Error())
			return
		}
		httpx.Internal(w, err)
		return
	}
	if stock > 0 {
		if _, err := tx.Exec(ctx, "INSERT INTO stock_movements (shop_id,product_id,delta,kind,note) VALUES ($1,$2,$3,'receipt','Начальный остаток')", shopID, id, stock); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, err)
		return
	}
	p, err := h.own(ctx, shopID, id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, p)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	limit, offset := httpx.Paging(r)
	args := []any{shopID}
	q := "SELECT " + productCols + " FROM products p WHERE p.shop_id = $1 AND p.deleted_at IS NULL"
	if st := r.URL.Query().Get("status"); st != "" {
		args = append(args, st)
		q += " AND p.status = $" + strconv.Itoa(len(args))
	}
	args = append(args, limit, offset)
	q += " ORDER BY p.id DESC LIMIT $" + strconv.Itoa(len(args)-1) + " OFFSET $" + strconv.Itoa(len(args))

	items, err := h.queryProducts(r.Context(), q, args...)
	if err == nil {
		err = h.loadCosts(r.Context(), items)
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) queryProducts(ctx context.Context, q string, args ...any) ([]*Product, error) {
	rows, err := h.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	items := []*Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, h.loadExtras(ctx, items)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	p, err := h.own(r.Context(), shopID, id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in productInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if msg := in.validate(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)

	var oldStock int
	var oldStatus string
	var old content
	err = tx.QueryRow(ctx, `SELECT stock, status, name, description, brand, details, tags, variants, category_id, variant_rows,
		  ARRAY(SELECT url FROM product_images WHERE product_id = products.id),
		  COALESCE((SELECT jsonb_agg(jsonb_build_object('name', a.name, 'value', a.value, 'group', a.group_name))
		    FROM product_attributes a WHERE a.product_id = products.id), '[]')
		FROM products WHERE id=$1 AND shop_id=$2 AND deleted_at IS NULL FOR UPDATE`, id, shopID).
		Scan(&oldStock, &oldStatus, &old.name, &old.description, &old.brand, &old.details, &old.tags, &old.variants,
			&old.categoryID, &old.variantRows, &old.images, &old.attributes)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !in.checkImages(old.images) {
		httpx.Error(w, http.StatusBadRequest, "image must be uploaded to the site")
		return
	}
	if msg := in.mergeStock(oldStock, old.variantRows); msg != "" {
		httpx.Error(w, http.StatusConflict, msg)
		return
	}
	changed := in.needsReview(old)
	// Одобренный товар нельзя незаметно подменить: после такой правки он снова ждёт модерации.
	if oldStatus == "published" && in.Status == nil && changed {
		pending := "pending"
		in.Status = &pending
	}
	tag, err := tx.Exec(ctx,
		`UPDATE products SET
		   category_id = COALESCE($3, category_id),
		   name        = COALESCE($4, name),
		   description = COALESCE($5, description),
		   price       = COALESCE($6, price),
		   stock       = COALESCE($7, stock),
		   sku = COALESCE($8, sku),
		   brand = COALESCE($9, brand),
		   details = COALESCE($10, details),
		   tags = COALESCE($11, tags),
		   variants = COALESCE($12, variants),
		   status = COALESCE($13, status),
		   cost = CASE WHEN $15 THEN $16 ELSE cost END,
		   content_version = content_version + CASE WHEN $14 THEN 1 ELSE 0 END,
		   updated_at  = now()
		 WHERE id = $1 AND shop_id = $2 AND deleted_at IS NULL`,
		id, shopID, in.CategoryID, in.Name, in.Description, in.Price, in.Stock, in.SKU, in.Brand, in.Details, in.Tags, in.Variants, in.Status, changed, in.Cost.Set, in.Cost.Value)
	if httpx.PgCode(err) == "23505" {
		httpx.Error(w, http.StatusConflict, "sku already exists")
		return
	}
	if httpx.PgCode(err) == "23503" {
		httpx.Error(w, http.StatusBadRequest, "unknown category")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	if err := replaceExtras(ctx, tx, id, &in); err != nil {
		if err.Error() == "variant has active orders" {
			httpx.Error(w, 409, err.Error())
			return
		}
		httpx.Internal(w, err)
		return
	}
	if in.Stock != nil && *in.Stock != oldStock {
		if _, err := tx.Exec(ctx, "INSERT INTO stock_movements (shop_id,product_id,delta,kind,note) VALUES ($1,$2,$3,'adjustment','Изменение в карточке товара')", shopID, id, *in.Stock-oldStock); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, err)
		return
	}
	p, err := h.own(ctx, shopID, id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

// Delete — «мягкое» удаление: заказы со ссылкой на товар остаются целыми.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	tag, err := h.pool.Exec(r.Context(),
		"UPDATE products SET deleted_at = now() WHERE id = $1 AND shop_id = $2 AND deleted_at IS NULL", id, shopID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setHidden(hidden bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		shopID, ok := shop.SellerShopID(w, r, h.pool)
		if !ok {
			return
		}
		id, ok := httpx.IDParam(w, r, "id")
		if !ok {
			return
		}
		tag, err := h.pool.Exec(r.Context(),
			"UPDATE products SET is_hidden = $3, updated_at = now() WHERE id = $1 AND shop_id = $2 AND deleted_at IS NULL",
			id, shopID, hidden)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			httpx.Error(w, http.StatusNotFound, "product not found")
			return
		}
		p, err := h.own(r.Context(), shopID, id)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, p)
	}
}

func (h *Handler) Hide() http.HandlerFunc { return h.setHidden(true) }
func (h *Handler) Show() http.HandlerFunc { return h.setHidden(false) }

func (h *Handler) SetStock(w http.ResponseWriter, r *http.Request) { h.updateStock(w, r, true) }

const visible = shop.PublicProductSQL

func (h *Handler) PublicList(w http.ResponseWriter, r *http.Request) {
	res, err := h.search(r, strings.TrimSpace(r.URL.Query().Get("q")))
	if err == nil && res.Total == 0 && res.query != "" {
		// Ничего не нашлось: возможно, в запросе опечатка.
		var fixed string
		fixed, err = CorrectQuery(r.Context(), h.pool, int64(httpx.QueryInt(r, "shop_id", 0)), res.query)
		if err == nil && fixed != "" {
			var retry *searchResult
			if retry, err = h.search(r, fixed); err == nil && retry.Total > 0 {
				retry.CorrectedQuery = fixed
				res = retry
			}
		}
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

type searchResult struct {
	Items  []*Product `json:"items"`
	Total  int        `json:"total"`
	Limit  int        `json:"limit"`
	Offset int        `json:"offset"`
	// CorrectedQuery — запрос, по которому нашлись товары, если в исходном была опечатка.
	CorrectedQuery string `json:"corrected_query,omitempty"`
	query          string
}

// search ищет товары витрины по фильтрам запроса r и тексту q.
func (h *Handler) search(r *http.Request, q string) (*searchResult, error) {
	limit, offset := httpx.Paging(r)
	qp := r.URL.Query()

	// Нулевой остаток = товар автоматически скрыт из каталога.
	where := []string{visible}
	if qp.Get("in_stock") != "all" {
		where = append(where, "p.stock > 0")
	}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	rank := ""
	if q != "" {
		// Морфология через search_vector; подстрока — для недонабранных слов и артикулов.
		args = append(args, q, "%"+likeEscape(q)+"%")
		tq := fmt.Sprintf("websearch_to_tsquery('russian', $%d)", len(args)-1)
		like := "$" + strconv.Itoa(len(args))
		where = append(where, "(p.search_vector @@ "+tq+" OR p.name ILIKE "+like+" OR p.description ILIKE "+like+" OR p.sku ILIKE "+like+")")
		// Совпадение по подстроке в названии без морфологии всё равно поднимаем выше описаний.
		rank = "ts_rank(p.search_vector, " + tq + ") + CASE WHEN p.name ILIKE " + like + " THEN 0.1 ELSE 0 END"
	}
	if v := httpx.QueryInt(r, "category_id", 0); v > 0 {
		add("(p.category_id = ? OR p.category_id IN (SELECT id FROM categories WHERE parent_id = ?))", int64(v))
	}
	if v := httpx.QueryInt(r, "shop_id", 0); v > 0 {
		add("p.shop_id = ?", int64(v))
	}
	if v := httpx.QueryInt(r, "collection_id", 0); v > 0 {
		add("EXISTS (SELECT 1 FROM shop_collection_items ci JOIN shop_collections c ON c.id=ci.collection_id WHERE ci.product_id=p.id AND c.id=? AND c.shop_id=p.shop_id AND c.active AND c.status='published')", int64(v))
	}
	if v, ok := httpx.QueryFloat(r, "min_price"); ok {
		add("effective_product_price(p.id,p.price,now()) >= ?", v)
	}
	if v, ok := httpx.QueryFloat(r, "max_price"); ok {
		add("effective_product_price(p.id,p.price,now()) <= ?", v)
	}
	order := "p.id DESC"
	if rank != "" {
		order = rank + " DESC, p.id DESC" // при поиске по умолчанию — по релевантности
	}
	switch qp.Get("sort") {
	case "price_asc":
		order = "effective_product_price(p.id,p.price,now()) ASC, p.id DESC"
	case "price_desc":
		order = "effective_product_price(p.id,p.price,now()) DESC, p.id DESC"
	case "new":
		order = "p.id DESC"
	}
	cond := strings.Join(where, " AND ")

	var total int
	err := h.pool.QueryRow(r.Context(),
		"SELECT COUNT(*) FROM products p JOIN shops s ON s.id = p.shop_id WHERE "+cond, args...).Scan(&total)
	if err != nil {
		return nil, err
	}
	args = append(args, limit, offset)
	items, err := h.queryProducts(r.Context(),
		"SELECT "+productCols+" FROM products p JOIN shops s ON s.id = p.shop_id WHERE "+cond+
			" ORDER BY "+order+" LIMIT $"+strconv.Itoa(len(args)-1)+" OFFSET $"+strconv.Itoa(len(args)),
		args...)
	if err != nil {
		return nil, err
	}
	if err = h.publicPrices(r.Context(), items); err != nil {
		return nil, err
	}
	return &searchResult{Items: items, Total: total, Limit: limit, Offset: offset, query: q}, nil
}

func (h *Handler) PublicGet(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	p, err := h.one(r.Context(), visible+" AND p.id = $1", id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "product not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = h.publicPrices(r.Context(), []*Product{p}); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) Categories(w http.ResponseWriter, r *http.Request) {
	query := "SELECT id, name, parent_id FROM categories ORDER BY id"
	var args []any
	if sid := httpx.QueryInt(r, "shop_id", 0); sid > 0 {
		args = []any{int64(sid)}
		query = `WITH RECURSIVE selected AS (SELECT c.id,c.name,c.parent_id FROM categories c WHERE EXISTS (SELECT 1 FROM products p JOIN shops s ON s.id=p.shop_id WHERE p.category_id=c.id AND p.shop_id=$1 AND p.status='published' AND NOT p.is_hidden AND p.deleted_at IS NULL AND s.status='approved' AND seller_active(s.owner_id)) UNION SELECT c.id,c.name,c.parent_id FROM categories c JOIN selected child ON child.parent_id=c.id) SELECT id,name,parent_id FROM selected ORDER BY id`
	}
	rows, err := h.pool.Query(r.Context(), query, args...)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	type cat struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		ParentID *int64 `json:"parent_id"`
	}
	out := []cat{}
	for rows.Next() {
		var c cat
		if err := rows.Scan(&c.ID, &c.Name, &c.ParentID); err != nil {
			httpx.Internal(w, err)
			return
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// likeEscape экранирует спецсимволы шаблона LIKE, чтобы «%» и «_» в поиске искались как обычные символы.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
