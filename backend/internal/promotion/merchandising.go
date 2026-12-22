package promotion

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"shopai/internal/httpx"
	"shopai/internal/shop"
)

type merchandiseInput struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Cover       string    `json:"cover_image_url"`
	ProductIDs  []int64   `json:"product_ids"`
	Active      bool      `json:"active"`
	Percent     int       `json:"discount_percent"`
	Starts      time.Time `json:"starts_at"`
	Ends        time.Time `json:"ends_at"`
}

func (h *Handler) Collections(w http.ResponseWriter, r *http.Request) { h.listMerchandise(w, r, false) }
func (h *Handler) Discounts(w http.ResponseWriter, r *http.Request)   { h.listMerchandise(w, r, true) }
func (h *Handler) SaveCollection(w http.ResponseWriter, r *http.Request) {
	h.saveMerchandise(w, r, false)
}
func (h *Handler) SaveDiscount(w http.ResponseWriter, r *http.Request) { h.saveMerchandise(w, r, true) }
func (h *Handler) DeleteCollection(w http.ResponseWriter, r *http.Request) {
	h.deleteMerchandise(w, r, false)
}
func (h *Handler) DeleteDiscount(w http.ResponseWriter, r *http.Request) {
	h.deleteMerchandise(w, r, true)
}
func merchandiseTables(discount bool) (string, string, string) {
	if discount {
		return "product_discounts", "product_discount_items", "discount_id"
	}
	return "shop_collections", "shop_collection_items", "collection_id"
}
func merchandiseSelect(discount bool) string {
	table, items, fk := merchandiseTables(discount)
	order := "i.product_id"
	if !discount {
		order = "i.sort_order,i.product_id"
	}
	return "SELECT to_jsonb(m) || jsonb_build_object('product_ids',COALESCE((SELECT jsonb_agg(i.product_id ORDER BY " + order + ") FROM " + items + " i WHERE i." + fk + "=m.id),'[]'::jsonb)) FROM " + table + " m "
}
func (h *Handler) listMerchandise(w http.ResponseWriter, r *http.Request, discount bool) {
	sid, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), merchandiseSelect(discount)+"WHERE m.shop_id=$1 ORDER BY m.id DESC", sid)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err = rows.Scan(&item); err != nil {
			httpx.Internal(w, err)
			return
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, out)
}
func (h *Handler) saveMerchandise(w http.ResponseWriter, r *http.Request, discount bool) {
	sid, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	var in merchandiseInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || utf8.RuneCountInString(in.Description) > 1000 || len(in.ProductIDs) < 1 || len(in.ProductIDs) > 200 || len(in.Cover) > 300 {
		httpx.Error(w, 400, "invalid merchandising fields")
		return
	}
	if discount && (in.Percent < 1 || in.Percent > 100 || in.Starts.IsZero() || !in.Ends.After(in.Starts)) {
		httpx.Error(w, 400, "invalid discount period or percent")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var id int64
	var oldCover string
	if r.Method != http.MethodPost {
		var valid bool
		id, valid = httpx.IDParam(w, r, "id")
		if !valid {
			return
		}
		table, _, _ := merchandiseTables(discount)
		err = tx.QueryRow(r.Context(), "SELECT id FROM "+table+" WHERE id=$1 AND shop_id=$2 FOR UPDATE", id, sid).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, 404, "promotion not found")
			return
		}
		if err == nil && !discount {
			err = tx.QueryRow(r.Context(), "SELECT cover_image_url FROM shop_collections WHERE id=$1", id).Scan(&oldCover)
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if !discount && in.Cover != oldCover && !shop.ValidImageURL(in.Cover) {
		httpx.Error(w, 400, "image must be uploaded to the site")
		return
	}
	var count int
	if err = tx.QueryRow(r.Context(), "SELECT count(*) FROM products WHERE shop_id=$1 AND id=ANY($2) AND deleted_at IS NULL", sid, in.ProductIDs).Scan(&count); err != nil {
		httpx.Internal(w, err)
		return
	}
	if count != len(in.ProductIDs) {
		httpx.Error(w, 400, "select products from your shop")
		return
	}
	if r.Method == http.MethodPost {
		if discount {
			err = tx.QueryRow(r.Context(), "INSERT INTO product_discounts(shop_id,name,discount_percent,starts_at,ends_at,active) VALUES($1,$2,$3,$4,$5,$6) RETURNING id", sid, in.Name, in.Percent, in.Starts, in.Ends, in.Active).Scan(&id)
		} else {
			err = tx.QueryRow(r.Context(), "INSERT INTO shop_collections(shop_id,name,description,cover_image_url,active) VALUES($1,$2,$3,$4,$5) RETURNING id", sid, in.Name, in.Description, in.Cover, in.Active).Scan(&id)
		}
	} else {
		var valid bool
		id, valid = httpx.IDParam(w, r, "id")
		if !valid {
			return
		}
		if discount {
			err = tx.QueryRow(r.Context(), "UPDATE product_discounts SET name=$3,discount_percent=$4,starts_at=$5,ends_at=$6,active=$7 WHERE id=$1 AND shop_id=$2 RETURNING id", id, sid, in.Name, in.Percent, in.Starts, in.Ends, in.Active).Scan(&id)
		} else {
			err = tx.QueryRow(r.Context(), `UPDATE shop_collections SET name=$3,description=$4,cover_image_url=$5,active=$6,
			 status=CASE WHEN (name,description,cover_image_url) IS DISTINCT FROM ($3::text,$4::text,$5::text) THEN 'pending' ELSE status END,
			 reason=CASE WHEN (name,description,cover_image_url) IS DISTINCT FROM ($3::text,$4::text,$5::text) THEN '' ELSE reason END,
			 content_version=content_version+CASE WHEN (name,description,cover_image_url) IS DISTINCT FROM ($3::text,$4::text,$5::text) THEN 1 ELSE 0 END
			 WHERE id=$1 AND shop_id=$2 RETURNING id`, id, sid, in.Name, in.Description, in.Cover, in.Active).Scan(&id)
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "promotion not found")
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	_, items, fk := merchandiseTables(discount)
	if _, err = tx.Exec(r.Context(), "DELETE FROM "+items+" WHERE "+fk+"=$1", id); err != nil {
		httpx.Internal(w, err)
		return
	}
	for index, pid := range in.ProductIDs {
		if discount {
			_, err = tx.Exec(r.Context(), "INSERT INTO product_discount_items(discount_id,product_id) VALUES($1,$2)", id, pid)
		} else {
			_, err = tx.Exec(r.Context(), "INSERT INTO shop_collection_items(collection_id,product_id,sort_order) VALUES($1,$2,$3)", id, pid, index)
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	var out json.RawMessage
	if err = tx.QueryRow(r.Context(), merchandiseSelect(discount)+"WHERE m.id=$1", id).Scan(&out); err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, out)
}
func (h *Handler) deleteMerchandise(w http.ResponseWriter, r *http.Request, discount bool) {
	sid, ok := shop.SellerShopID(w, r, h.pool)
	if !ok {
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	table, _, _ := merchandiseTables(discount)
	tag, err := h.pool.Exec(r.Context(), "DELETE FROM "+table+" WHERE id=$1 AND shop_id=$2", id, sid)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 404, "promotion not found")
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) PublicCollections(w http.ResponseWriter, r *http.Request) {
	sid, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	rows, err := h.pool.Query(r.Context(), `SELECT c.id,c.name,c.description,COALESCE(NULLIF(c.cover_image_url,''),(SELECT im.url FROM shop_collection_items ci JOIN products p ON p.id=ci.product_id JOIN product_images im ON im.product_id=p.id WHERE ci.collection_id=c.id AND p.status='published' AND NOT p.is_hidden AND p.deleted_at IS NULL ORDER BY ci.sort_order,im.sort_order,im.id LIMIT 1),''),
 (SELECT count(*) FROM shop_collection_items ci JOIN products p ON p.id=ci.product_id WHERE ci.collection_id=c.id AND p.status='published' AND NOT p.is_hidden AND p.deleted_at IS NULL)
 FROM shop_collections c JOIN shops s ON s.id=c.shop_id WHERE c.shop_id=$1 AND c.active AND c.status='published' AND s.status='approved' AND seller_active(s.owner_id) ORDER BY c.id`, sid)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	type item struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Cover       string `json:"cover_image_url"`
		Count       int    `json:"product_count"`
	}
	out := []item{}
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.ID, &v.Name, &v.Description, &v.Cover, &v.Count); err != nil {
			httpx.Internal(w, err)
			return
		}
		if v.Count > 0 {
			out = append(out, v)
		}
	}
	if err = rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, out)
}
