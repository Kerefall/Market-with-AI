package admin

import (
	"encoding/json"
	"net/http"
	"shopai/internal/httpx"
	"strings"
	"unicode/utf8"
)

// Администратору доступны все статусы и полные карточки, включая ещё не опубликованные.
func (h *Handler) Products(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	id := httpx.QueryInt(r, "id", 0)
	query := `SELECT (to_jsonb(p)-'cost')||jsonb_build_object('shop_name',s.name,'last_decision',(SELECT jsonb_build_object('decision',m.decision,'reason',m.reason,'created_at',m.created_at) FROM moderation_records m WHERE m.product_id=p.id ORDER BY m.id DESC LIMIT 1),'category_name',COALESCE(c.name,''),'images',COALESCE((SELECT jsonb_agg(jsonb_build_object('url',i.url,'sort_order',i.sort_order) ORDER BY i.sort_order,i.id) FROM product_images i WHERE i.product_id=p.id),'[]'::jsonb),'attributes',COALESCE((SELECT jsonb_agg(jsonb_build_object('name',a.name,'value',a.value,'group',a.group_name)) FROM product_attributes a WHERE a.product_id=p.id),'[]'::jsonb)) FROM products p JOIN shops s ON s.id=p.shop_id LEFT JOIN categories c ON c.id=p.category_id WHERE p.deleted_at IS NULL AND ($1='' OR p.status=$1) AND ($2=0 OR p.id=$2) ORDER BY p.status='pending' DESC,p.created_at DESC,p.id DESC LIMIT $3 OFFSET $4`
	h.list(w, r, query, r.URL.Query().Get("status"), id, limit, offset)
}

// list отдаёт строки запроса, каждая из которых — готовый JSON-объект, с пометками автопроверки.
func (h *Handler) list(w http.ResponseWriter, r *http.Request, query string, args ...any) {
	rows, err := h.pool.Query(r.Context(), query, args...)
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
		if item, err = withFlags(item); err != nil {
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
	h.list(w, r, `SELECT to_jsonb(s)||jsonb_build_object('last_decision',(SELECT jsonb_build_object('decision',m.decision,'reason',m.reason,'created_at',m.created_at) FROM moderation_records m WHERE m.shop_id=s.id ORDER BY m.id DESC LIMIT 1),'owner_email',u.email,'owner_blocked',u.is_blocked,'owner_name',u.display_name,'products_count',(SELECT count(*) FROM products p WHERE p.shop_id=s.id AND p.deleted_at IS NULL)) FROM shops s JOIN users u ON u.id=s.owner_id WHERE ($1='' OR s.status=$1) ORDER BY (s.status='pending' OR s.pending_changes IS NOT NULL) DESC,s.created_at DESC,s.id DESC LIMIT $2 OFFSET $3`, r.URL.Query().Get("status"), limit, offset)
}

// Reviews: GET /api/admin/reviews?status=pending
func (h *Handler) Reviews(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	h.list(w, r, `SELECT to_jsonb(r)||jsonb_build_object('product_name',p.name,'shop_name',s.name,'author',COALESCE(NULLIF(u.display_name,''),'Покупатель')) FROM reviews r JOIN products p ON p.id=r.product_id JOIN shops s ON s.id=p.shop_id JOIN users u ON u.id=r.user_id WHERE ($1='' OR r.status=$1) ORDER BY r.status='pending' DESC,r.created_at DESC LIMIT $2 OFFSET $3`, r.URL.Query().Get("status"), limit, offset)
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
