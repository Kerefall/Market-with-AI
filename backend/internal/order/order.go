package order

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"shopai/internal/analytics"
	"shopai/internal/auth"
	"shopai/internal/catalog"
	"shopai/internal/httpx"
	"shopai/internal/notify"
	"shopai/internal/payment"
	"shopai/internal/promotion"
	"shopai/internal/shop"
)

type Handler struct {
	pool           *pgxpool.Pool
	requirePayment bool
}

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool, requirePayment: true} }

// RequirePayment: без онлайн-оплаты заказ оплачивают при получении, и ждать оплату до сборки нельзя.
func (h *Handler) RequirePayment(on bool) { h.requirePayment = on }

type Item struct {
	VariantID    string  `json:"variant_id"`
	VariantLabel string  `json:"variant_label"`
	PhotoURL     string  `json:"photo_url"`
	ProductID    int64   `json:"product_id"`
	ProductName  string  `json:"product_name"`
	Quantity     int     `json:"quantity"`
	UnitPrice    float64 `json:"unit_price"`
}

type HistoryEntry struct {
	Status    string    `json:"status"`
	ChangedAt time.Time `json:"changed_at"`
}

type Order struct {
	BuyerID         *int64         `json:"buyer_id,omitempty"`
	DiscountAmount  float64        `json:"discount_amount"`
	PromoCode       string         `json:"promo_code"`
	ID              int64          `json:"id"`
	ShopID          int64          `json:"shop_id"`
	Number          string         `json:"number"`
	CustomerName    string         `json:"customer_name"`
	CustomerPhone   string         `json:"customer_phone"`
	CustomerEmail   string         `json:"customer_email"`
	DeliveryAddress string         `json:"delivery_address"`
	DeliveryMethod  string         `json:"delivery_method"`
	TotalAmount     float64        `json:"total_amount"`
	Status          string         `json:"status"`         // new | assembling | shipped | delivered | cancelled
	PaymentStatus   string         `json:"payment_status"` // unpaid | paid | failed
	CreatedAt       time.Time      `json:"created_at"`
	Items           []Item         `json:"items,omitempty"`
	History         []HistoryEntry `json:"history,omitempty"`
}

const cols = "id, shop_id, number, customer_name, customer_phone, customer_email, delivery_address, total_amount::float8, status, payment_status, created_at, delivery_method, buyer_id, discount_amount::float8, promo_code"

type scanner interface{ Scan(dest ...any) error }

func scanOrder(s scanner) (*Order, error) {
	var o Order
	err := s.Scan(&o.ID, &o.ShopID, &o.Number, &o.CustomerName, &o.CustomerPhone, &o.CustomerEmail,
		&o.DeliveryAddress, &o.TotalAmount, &o.Status, &o.PaymentStatus, &o.CreatedAt, &o.DeliveryMethod, &o.BuyerID, &o.DiscountAmount, &o.PromoCode)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

type apiErr struct {
	Status int
	Msg    string
}

func (e *apiErr) Error() string { return e.Msg }

func (h *Handler) loadDetails(ctx context.Context, o *Order) error {
	o.Items = []Item{}
	o.History = []HistoryEntry{}
	rows, err := h.pool.Query(ctx,
		`SELECT product_id, product_name, quantity, unit_price::float8, variant_id,variant_label,COALESCE((SELECT url FROM product_images WHERE product_id=order_items.product_id ORDER BY sort_order,id LIMIT 1), '') FROM order_items WHERE order_id = $1 ORDER BY id`, o.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ProductID, &it.ProductName, &it.Quantity, &it.UnitPrice, &it.VariantID, &it.VariantLabel, &it.PhotoURL); err != nil {
			rows.Close()
			return err
		}
		o.Items = append(o.Items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = h.pool.Query(ctx,
		`SELECT status, changed_at FROM order_status_history WHERE order_id = $1 ORDER BY id`, o.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var e HistoryEntry
		if err := rows.Scan(&e.Status, &e.ChangedAt); err != nil {
			rows.Close()
			return err
		}
		o.History = append(o.History, e)
	}
	rows.Close()
	return rows.Err()
}

func newNumber() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("ORD-%s-%s", time.Now().Format("060102"), strings.ToUpper(hex.EncodeToString(b)))
}

// ---------- Покупатель (без аккаунта) ----------

type createInput struct {
	RequestID        string `json:"request_id,omitempty"`
	AnalyticsSession string `json:"analytics_session"`
	BuyerID          *int64 `json:"-"`
	PromoCode        string `json:"promo_code"`
	CustomerName     string `json:"customer_name"`
	CustomerPhone    string `json:"customer_phone"`
	CustomerEmail    string `json:"customer_email"`
	DeliveryAddress  string `json:"delivery_address"`
	DeliveryMethod   string `json:"delivery_method"`
	Items            []struct {
		ProductID int64  `json:"product_id"`
		VariantID string `json:"variant_id"`
		Quantity  int    `json:"quantity"`
	} `json:"items"`
}

func (in *createInput) validate() string {
	if in.RequestID != "" && !analytics.ValidSession(in.RequestID) {
		return "invalid checkout request"
	}
	if in.AnalyticsSession != "" && !analytics.ValidSession(in.AnalyticsSession) {
		return "invalid analytics session"
	}
	if in.DeliveryMethod == "" {
		in.DeliveryMethod = "courier"
	}
	if in.DeliveryMethod != "courier" && in.DeliveryMethod != "pickup" && in.DeliveryMethod != "collection" {
		return "invalid delivery method"
	}
	in.CustomerName = strings.TrimSpace(in.CustomerName)
	in.CustomerPhone = strings.TrimSpace(in.CustomerPhone)
	in.CustomerEmail = strings.TrimSpace(in.CustomerEmail)
	in.DeliveryAddress = strings.TrimSpace(in.DeliveryAddress)
	if in.CustomerName == "" || in.CustomerPhone == "" || in.DeliveryAddress == "" {
		return "customer_name, customer_phone and delivery_address are required"
	}
	if !httpx.ValidEmail(in.CustomerEmail) {
		return "bad customer_email"
	}
	if utf8.RuneCountInString(in.CustomerName) > 200 || utf8.RuneCountInString(in.CustomerPhone) > 50 || utf8.RuneCountInString(in.DeliveryAddress) > 500 {
		return "customer data is too long"
	}
	if len(in.Items) == 0 || len(in.Items) > 50 {
		return "items must contain 1..50 positions"
	}
	return ""
}

type line struct {
	variantID    string
	variantLabel string
	variants     []catalog.Variant
	productID    int64
	shopID       int64
	name         string
	price        float64
	stock        int
	qty          int
}

// create: корзина с товарами нескольких магазинов разбивается на отдельные заказы по магазинам.
// Остатки списываются в той же транзакции, строки товаров блокируются (FOR UPDATE).
func (h *Handler) create(ctx context.Context, in createInput) ([]*Order, error) {
	qty := map[int64]int{}
	for _, it := range in.Items {
		if it.ProductID <= 0 || it.Quantity <= 0 || it.Quantity > 1000 {
			return nil, &apiErr{400, "invalid item"}
		}
		qty[it.ProductID] += it.Quantity
		if qty[it.ProductID] > 1000 {
			return nil, &apiErr{400, "invalid item"}
		}
	}
	ids := make([]int64, 0, len(qty))
	for id := range qty {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	fingerprint := ""
	if in.RequestID != "" {
		// Повтор запроса после сетевой ошибки возвращает те же заказы и не резервирует товар повторно.
		raw, err := json.Marshal(struct {
			Input   createInput
			BuyerID *int64
		}{in, in.BuyerID})
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(raw)
		fingerprint = hex.EncodeToString(sum[:])
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", in.RequestID); err != nil {
			return nil, err
		}
		var previous string
		var previousIDs []int64
		err = tx.QueryRow(ctx, "SELECT fingerprint,order_ids FROM checkout_requests WHERE id=$1::uuid", in.RequestID).Scan(&previous, &previousIDs)
		if err == nil {
			if previous != fingerprint {
				return nil, &apiErr{409, "checkout request does not match"}
			}
			rows, err := tx.Query(ctx, "SELECT "+cols+" FROM orders WHERE id=ANY($1) ORDER BY shop_id", previousIDs)
			if err != nil {
				return nil, err
			}
			result := []*Order{}
			for rows.Next() {
				o, err := scanOrder(rows)
				if err != nil {
					rows.Close()
					return nil, err
				}
				result = append(result, o)
			}
			rows.Close()
			if err = rows.Err(); err != nil {
				return nil, err
			}
			if len(result) != len(previousIDs) {
				return nil, &apiErr{409, "checkout request does not match"}
			}
			if err = tx.Commit(ctx); err != nil {
				return nil, err
			}
			return result, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}

	rows, err := tx.Query(ctx,
		`SELECT p.id, p.shop_id, p.name, effective_product_price(p.id,p.price,now())::float8, p.stock,effective_product_variants(p.id,p.variant_rows,now())
		 FROM products p JOIN shops s ON s.id = p.shop_id
		 WHERE p.id = ANY($1) AND p.deleted_at IS NULL AND p.status = 'published'
		   AND NOT p.is_hidden AND s.status = 'approved' AND seller_active(s.owner_id)
		 ORDER BY p.id FOR UPDATE OF p`, ids)
	if err != nil {
		return nil, err
	}
	var lines []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.productID, &l.shopID, &l.name, &l.price, &l.stock, &l.variants); err != nil {
			rows.Close()
			return nil, err
		}
		l.qty = qty[l.productID]
		lines = append(lines, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(lines) != len(ids) {
		return nil, &apiErr{http.StatusBadRequest, "some products are unavailable"}
	}
	for _, l := range lines {
		if l.stock < l.qty {
			return nil, &apiErr{http.StatusConflict, fmt.Sprintf("not enough stock for %q (available: %d)", l.name, l.stock)}
		}
	}

	// Цены и остатки выбранных вариантов берутся только с сервера.
	expanded := []line{}
	for _, base := range lines {
		for _, item := range in.Items {
			if item.ProductID != base.productID {
				continue
			}
			l := base
			l.qty = item.Quantity
			l.variantID = item.VariantID
			if len(base.variants) > 0 {
				found := false
				for _, v := range base.variants {
					if v.ID == item.VariantID {
						l.price = v.Price
						l.stock = v.Stock
						l.variantLabel = strings.TrimSpace(v.Color + " " + v.Size)
						found = true
						break
					}
				}
				if !found {
					return nil, &apiErr{400, "product variant is required"}
				}
			} else if item.VariantID != "" {
				return nil, &apiErr{400, "product variant not found"}
			}
			expanded = append(expanded, l)
		}
	}
	variantQty := map[string]int{}
	for _, l := range expanded {
		key := fmt.Sprint(l.productID) + ":" + l.variantID
		variantQty[key] += l.qty
		if variantQty[key] > l.stock {
			return nil, &apiErr{409, "not enough stock"}
		}
	}
	lines = expanded
	byShop := map[int64][]line{}
	var shopIDs []int64
	for _, l := range lines {
		if _, ok := byShop[l.shopID]; !ok {
			shopIDs = append(shopIDs, l.shopID)
		}
		byShop[l.shopID] = append(byShop[l.shopID], l)
	}
	sort.Slice(shopIDs, func(i, j int) bool { return shopIDs[i] < shopIDs[j] })
	if in.PromoCode != "" && len(shopIDs) != 1 {
		return nil, &apiErr{http.StatusBadRequest, "promo code applies to one shop only"}
	}

	var result []*Order
	for _, sid := range shopIDs {
		total := 0.0
		for _, l := range byShop[sid] {
			total += l.price * float64(l.qty)
		}
		discount, err := promotion.Discount(ctx, tx, sid, in.PromoCode, total, true)
		if errors.Is(err, promotion.ErrPromo) {
			return nil, &apiErr{http.StatusBadRequest, err.Error()}
		}
		if err != nil {
			return nil, err
		}
		o, err := scanOrder(tx.QueryRow(ctx,
			`INSERT INTO orders (shop_id, number, customer_name, customer_phone, customer_email, delivery_address, total_amount, delivery_method, buyer_id, discount_amount, promo_code,analytics_session)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,NULLIF($12,'')::uuid) RETURNING `+cols,
			sid, newNumber(), in.CustomerName, in.CustomerPhone, in.CustomerEmail, in.DeliveryAddress, total-discount, in.DeliveryMethod, in.BuyerID, discount, strings.ToUpper(strings.TrimSpace(in.PromoCode)), in.AnalyticsSession))
		if err != nil {
			return nil, err
		}
		if in.AnalyticsSession != "" {
			if _, err = tx.Exec(ctx, "INSERT INTO shop_events(shop_id,session_id,event) VALUES($1,$2::uuid,'created') ON CONFLICT DO NOTHING", sid, in.AnalyticsSession); err != nil {
				return nil, err
			}
		}
		o.Items = []Item{}
		sold := map[int64]int{}
		for _, l := range byShop[sid] {
			sold[l.productID] += l.qty
			if _, err := tx.Exec(ctx,
				`INSERT INTO order_items (order_id, product_id, product_name, quantity, unit_price,variant_id,variant_label,unit_cost)
				 VALUES ($1, $2, $3, $4, $5,$6,$7,(SELECT cost FROM products WHERE id=$2))`, o.ID, l.productID, l.name, l.qty, l.price, l.variantID, l.variantLabel); err != nil {
				return nil, err
			}
			if err := catalog.AdjustVariantStock(ctx, tx, l.productID, l.variantID, -l.qty); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO stock_movements (shop_id,product_id,delta,kind,note) VALUES ($1,$2,$3,'reserve',$4)", sid, l.productID, -l.qty, "Заказ "+o.Number); err != nil {
				return nil, err
			}
			o.Items = append(o.Items, Item{VariantID: l.variantID, VariantLabel: l.variantLabel, ProductID: l.productID, ProductName: l.name, Quantity: l.qty, UnitPrice: l.price})
		}
		if _, err := tx.Exec(ctx,
			"INSERT INTO order_status_history (order_id, status, changed_by) VALUES ($1, 'new', NULL)", o.ID); err != nil {
			return nil, err
		}
		if err := notifyCreated(ctx, tx, o); err != nil {
			return nil, err
		}
		if err := notifyLowStock(ctx, tx, sid, sold); err != nil {
			return nil, err
		}
		result = append(result, o)
	}
	if in.RequestID != "" {
		ids := make([]int64, 0, len(result))
		for _, o := range result {
			ids = append(ids, o.ID)
		}
		if _, err = tx.Exec(ctx, "INSERT INTO checkout_requests(id,fingerprint,order_ids) VALUES($1::uuid,$2,$3)", in.RequestID, fingerprint, ids); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in createInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if claims := auth.FromContext(r.Context()); claims != nil {
		in.BuyerID = &claims.UserID
	}
	if msg := in.validate(); msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	orders, err := h.create(r.Context(), in)
	if err != nil {
		var ae *apiErr
		if errors.As(err, &ae) {
			httpx.Error(w, ae.Status, ae.Msg)
			return
		}
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"orders": orders})
}

// Track — статус заказа по номеру и email покупателя.
func (h *Handler) Track(w http.ResponseWriter, r *http.Request) {
	number := chi.URLParam(r, "number")
	email := r.URL.Query().Get("email")
	o, err := scanOrder(h.pool.QueryRow(r.Context(),
		"SELECT "+cols+" FROM orders WHERE number = $1 AND lower(customer_email) = lower($2)", number, email))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := h.loadDetails(r.Context(), o); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

// ---------- Селлер ----------

func (h *Handler) SellerList(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	limit, offset := httpx.Paging(r)
	args := []any{shopID}
	q := "SELECT " + cols + " FROM orders WHERE shop_id = $1"
	if st := r.URL.Query().Get("status"); st != "" {
		args = append(args, st)
		q += " AND status = $" + strconv.Itoa(len(args))
	}
	args = append(args, limit, offset)
	q += " ORDER BY created_at DESC, id DESC LIMIT $" + strconv.Itoa(len(args)-1) + " OFFSET $" + strconv.Itoa(len(args))

	rows, err := h.pool.Query(r.Context(), q, args...)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	items := []*Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			httpx.Internal(w, err)
			return
		}
		items = append(items, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) SellerGet(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	o, err := scanOrder(h.pool.QueryRow(r.Context(),
		"SELECT "+cols+" FROM orders WHERE id = $1 AND shop_id = $2", id, shopID))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := h.loadDetails(r.Context(), o); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

var transitions = map[string][]string{
	"new":        {"assembling", "cancelled"},
	"assembling": {"shipped", "cancelled"},
	"shipped":    {"delivered"},
}

func allowed(from, to string) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// ChangeStatus: new → assembling → shipped → delivered; отмена из new/assembling возвращает остатки.
func (h *Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	shopID, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	claims := auth.FromContext(r.Context())
	ctx := r.Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(ctx)

	var cur, payStatus string
	var total float64
	err = tx.QueryRow(ctx, "SELECT status,payment_status,total_amount::float8 FROM orders WHERE id = $1 AND shop_id = $2 FOR UPDATE", id, shopID).Scan(&cur, &payStatus, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "order not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	// Повторная отмена не создаёт второй возврат и не возвращает остатки ещё раз.
	if cur == "cancelled" && in.Status == "cancelled" {
		// Для старого отменённого заказа оформляем только возврат оплаты, не меняя склад и историю.
		if total > 0 && payStatus == "paid" {
			if err = payment.QueueRefund(ctx, tx, id); err != nil {
				httpx.Internal(w, err)
				return
			}
			if err = tx.Commit(ctx); err != nil {
				httpx.Internal(w, err)
				return
			}
		} else {
			tx.Rollback(ctx)
		}
		h.SellerGet(w, r)
		return
	}
	if h.requirePayment && in.Status != "cancelled" && total > 0 && payStatus != "paid" {
		httpx.Error(w, http.StatusConflict, "order must be paid before fulfillment")
		return
	}
	if !allowed(cur, in.Status) {
		httpx.Error(w, http.StatusConflict, fmt.Sprintf("cannot change status from %q to %q", cur, in.Status))
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE orders SET status = $2 WHERE id = $1", id, in.Status); err != nil {
		httpx.Internal(w, err)
		return
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO order_status_history (order_id, status, changed_by) VALUES ($1, $2, $3)",
		id, in.Status, claims.UserID); err != nil {
		httpx.Internal(w, err)
		return
	}
	var number, buyerEmail string
	if err := tx.QueryRow(ctx, "SELECT number, customer_email FROM orders WHERE id = $1", id).Scan(&number, &buyerEmail); err != nil {
		httpx.Internal(w, err)
		return
	}
	subject, body := notify.OrderStatusBuyer(number, in.Status)
	if err := notify.Enqueue(ctx, tx, buyerEmail, subject, body); err != nil {
		httpx.Internal(w, err)
		return
	}
	if in.Status == "cancelled" && total > 0 && payStatus == "paid" {
		if err := payment.QueueRefund(ctx, tx, id); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if in.Status == "cancelled" {
		if err := releaseOrder(ctx, tx, id, fmt.Sprintf("Отмена заказа #%d", id)); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Internal(w, err)
		return
	}
	o, err := scanOrder(h.pool.QueryRow(ctx, "SELECT "+cols+" FROM orders WHERE id = $1", id))
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := h.loadDetails(ctx, o); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}
