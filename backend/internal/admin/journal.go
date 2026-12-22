package admin

import (
	"net/http"

	"shopai/internal/httpx"
)

// Journal: GET /api/admin/journal?kind=product — кто, когда и что решил. Новые записи сверху.
// Журнал только читается: решения попадают в него в одной транзакции с самим действием.
func (h *Handler) Journal(w http.ResponseWriter, r *http.Request) {
	limit, offset := httpx.Paging(r)
	h.list(w, r, `SELECT to_jsonb(j) FROM (
			SELECT m.id, m.decision, m.reason, m.created_at,
				COALESCE(NULLIF(a.display_name, ''), a.email, '') AS moderator,
				CASE WHEN m.review_id IS NOT NULL THEN 'review' WHEN m.collection_id IS NOT NULL THEN 'collection'
					WHEN m.user_id IS NOT NULL THEN 'user' WHEN m.product_id IS NOT NULL THEN 'product' ELSE 'shop' END AS kind,
				COALESCE(rp.name, c.name, t.email, p.name, s.name, '') AS target_name
			FROM moderation_records m LEFT JOIN users a ON a.id = m.moderator_id
			LEFT JOIN products p ON p.id = m.product_id LEFT JOIN shops s ON s.id = m.shop_id
			LEFT JOIN reviews rv ON rv.id = m.review_id LEFT JOIN products rp ON rp.id = rv.product_id
			LEFT JOIN shop_collections c ON c.id = m.collection_id LEFT JOIN users t ON t.id = m.user_id) j
		WHERE ($1 = '' OR j.kind = $1) ORDER BY j.id DESC LIMIT $2 OFFSET $3`,
		r.URL.Query().Get("kind"), limit, offset)
}
