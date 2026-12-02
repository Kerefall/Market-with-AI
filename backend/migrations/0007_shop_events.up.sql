BEGIN;
ALTER TABLE orders ADD COLUMN analytics_session UUID;
CREATE TABLE shop_events (
 shop_id BIGINT NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
 session_id UUID NOT NULL,
 event TEXT NOT NULL CHECK(event IN ('view','cart','checkout','created')),
 event_date DATE NOT NULL DEFAULT CURRENT_DATE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(shop_id,session_id,event,event_date)
);
CREATE INDEX idx_shop_events_period ON shop_events(shop_id,created_at);
COMMIT;
