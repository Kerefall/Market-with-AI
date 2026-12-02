package admin

import (
	"encoding/json"
	"net/http"
	"shopai/internal/auth"
	"shopai/internal/httpx"
	"strings"
	"unicode/utf8"
)

// Администратору доступны все статусы и полные карточки, включая ещё не опубликованные.
func (h *Handler) Products(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	id := httpx.QueryInt(r, "id", 0)
	query := `SELECT to_jsonb(p)||jsonb_build_object('shop_name',s.name,'category_name',COALESCE(c.name,''),'images',COALESCE((SELECT jsonb_agg(jsonb_build_object('url',i.url,'sort_order',i.sort_order) ORDER BY i.sort_order,i.id) FROM product_images i WHERE i.product_id=p.id),'[]'::jsonb),'attributes',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',a.name,'value',a.value,'group',a.group_name)) FROM product_attributes a WHERE a.product_id=p.id),'[]'::jsonb)) FROM products p JOIN shops s ON s.id=p.shop_id LEFT JOIN categories c ON c.id=p.category_id WHERE p.deleted_at IS NULL AND ($1='' OR p.status=$1) AND ($2=0 OR p.id=$2) ORDER BY p.created_at DESC,p.id DESC LIMIT $3 OFFSET $4`
	rows, err := h.pool.Query(r.Context(), query, r.URL.Query().Get("status"), id, limit, offset)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err = rows.Scan(&item); err != nil {
			httpx.Internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, items)
}
func (h *Handler) Shops(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	rows, err := h.pool.Query(r.Context(), `SELECT to_jsonb(s)||jsonb_build_object('owner_email',u.email,'owner_name',u.display_name,'products_count',(SELECT count(*) FROM products p WHERE p.shop_id=s.id AND p.deleted_at IS NULL)) FROM shops s JOIN users u ON u.id=s.owner_id WHERE ($1='' OR s.status=$1) ORDER BY s.created_at DESC,s.id DESC LIMIT $2 OFFSET $3`, r.URL.Query().Get("status"), limit, offset)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err = rows.Scan(&item); err != nil {
			httpx.Internal(w, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, items)
}
func (h *Handler) ShopStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IDParam(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.Status != "approved" && in.Status != "blocked" && in.Status != "rejected" {
		httpx.Error(w, 400, "invalid shop status")
		return
	}
	if (in.Status == "blocked" || in.Status == "rejected") && strings.TrimSpace(in.Reason) == "" {
		httpx.Error(w, 400, "reason is required when rejecting")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), "UPDATE shops SET status=$2 WHERE id=$1", id, in.Status)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 404, "shop not found")
		return
	}
	_, err = tx.Exec(r.Context(), "INSERT INTO moderation_records(shop_id,moderator_id,decision,reason) VALUES($1,$2,$3,$4)", id, auth.FromContext(r.Context()).UserID, in.Status, strings.TrimSpace(in.Reason))
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": in.Status})
}

type AssistantSettings struct {
	SystemPrompt string `json:"system_prompt"`
	DailyLimit   int    `json:"daily_limit"`
}

func (h *Handler) AssistantSettings(w http.ResponseWriter, r *http.Request) {
	var settings AssistantSettings
	if r.Method == http.MethodPatch {
		if !httpx.Decode(w, r, &settings) {
			return
		}
		settings.SystemPrompt = strings.TrimSpace(settings.SystemPrompt)
		if settings.DailyLimit < 1 || settings.DailyLimit > 10000 || utf8.RuneCountInString(settings.SystemPrompt) < 1 || utf8.RuneCountInString(settings.SystemPrompt) > 5000 {
			httpx.Error(w, 400, "invalid assistant settings")
			return
		}
		if _, err := h.pool.Exec(r.Context(), "UPDATE assistant_settings SET system_prompt=$1,daily_limit=$2 WHERE id=true", settings.SystemPrompt, settings.DailyLimit); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	if err := h.pool.QueryRow(r.Context(), "SELECT system_prompt,daily_limit FROM assistant_settings WHERE id=true").Scan(&settings.SystemPrompt, &settings.DailyLimit); err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.JSON(w, 200, settings)
}
