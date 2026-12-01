-- +goose Up
-- Correo por Microsoft 365 (Graph, OAuth client credentials) como alternativa a SMTP.
-- Los datos de cada modalidad se conservan al cambiar de una a otra.
ALTER TABLE smtp_config
    ADD COLUMN mode          text NOT NULL DEFAULT 'smtp' CHECK (mode IN ('smtp', 'graph')),
    ADD COLUMN tenant_id     text NOT NULL DEFAULT '',
    ADD COLUMN client_id     text NOT NULL DEFAULT '',
    ADD COLUMN client_secret text NOT NULL DEFAULT '';   -- cifrado con MDM_SECRET_KEY

-- +goose Down
ALTER TABLE smtp_config DROP COLUMN mode, DROP COLUMN tenant_id, DROP COLUMN client_id, DROP COLUMN client_secret;
