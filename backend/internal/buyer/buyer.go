package buyer

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"strings"
)

type Handler struct{ pool *pgxpool.Pool }

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

type Address struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Address   string `json:"address"`
	IsDefault bool   `json:"is_default"`
}

func (h *Handler) Addresses(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context()).UserID
	if r.Method == http.MethodGet {
		rows, err := h.pool.Query(r.Context(), "SELECT id,method,address,is_default FROM buyer_addresses WHERE user_id=$1 ORDER BY is_default DESC,id DESC", user)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		items := []Address{}
		for rows.Next() {
			var a Address
			if err = rows.Scan(&a.ID, &a.Method, &a.Address, &a.IsDefault); err != nil {
				httpx.Internal(w, err)
				return
			}
			items = append(items, a)
		}
		if err = rows.Err(); err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.JSON(w, 200, items)
		return
	}
	var in Address
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Address = strings.TrimSpace(in.Address)
	if (in.Method != "courier" && in.Method != "pickup" && in.Method != "collection") || len([]rune(in.Address)) < 1 || len([]rune(in.Address)) > 500 {
		httpx.Error(w, 400, "invalid address")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	// Сериализуем изменение адресов одного аккаунта и его адреса по умолчанию.
	var id int64
	if err = tx.QueryRow(r.Context(), "SELECT id FROM users WHERE id=$1 FOR UPDATE", user).Scan(&id); err != nil {
		httpx.Internal(w, err)
		return
	}
	var count int
	err = tx.QueryRow(r.Context(), "SELECT count(*) FROM buyer_addresses WHERE user_id=$1", user).Scan(&count)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if count >= 20 {
		httpx.Error(w, 409, "address limit reached")
		return
	}
	if in.IsDefault {
		if _, err = tx.Exec(r.Context(), "UPDATE buyer_addresses SET is_default=false WHERE user_id=$1 AND method=$2", user, in.Method); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	err = tx.QueryRow(r.Context(), "INSERT INTO buyer_addresses(user_id,method,address,is_default) VALUES($1,$2,$3,$4) RETURNING id", user, in.Method, in.Address, in.IsDefault).Scan(&in.ID)
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 201, in)
}
func (h *Handler) DeleteAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	tag, err := h.pool.Exec(r.Context(), "DELETE FROM buyer_addresses WHERE id=$1 AND user_id=$2", id, auth.FromContext(r.Context()).UserID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 404, "address not found")
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) Favorites(w http.ResponseWriter, r *http.Request) {
	user := auth.FromContext(r.Context()).UserID
	if r.Method == http.MethodGet {
		rows, err := h.pool.Query(r.Context(), "SELECT product_id FROM favorites WHERE user_id=$1 ORDER BY product_id DESC", user)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		ids := []int64{}
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				httpx.Internal(w, err)
				return
			}
			ids = append(ids, id)
		}
		if err = rows.Err(); err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.JSON(w, 200, ids)
		return
	}
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		if _, err := h.pool.Exec(r.Context(), "DELETE FROM favorites WHERE user_id=$1 AND product_id=$2", user, id); err != nil {
			httpx.Internal(w, err)
			return
		}
	} else {
		tag, err := h.pool.Exec(r.Context(), "INSERT INTO favorites(user_id,product_id) SELECT $1,id FROM products WHERE id=$2 AND deleted_at IS NULL ON CONFLICT DO NOTHING", user, id)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			err = h.pool.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM favorites WHERE user_id=$1 AND product_id=$2)", user, id).Scan(&exists)
			if err != nil {
				httpx.Internal(w, err)
				return
			}
			if !exists {
				httpx.Error(w, 404, "product not found")
				return
			}
		}
	}
	w.WriteHeader(204)
}
