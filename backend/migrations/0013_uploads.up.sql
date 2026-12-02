-- Загруженные изображения хранятся в базе: на хостингах с временным диском (Render) файлы пропадают при перезапуске.
CREATE TABLE uploads (
    name         TEXT PRIMARY KEY,
    content_type TEXT NOT NULL,
    data         BYTEA NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
