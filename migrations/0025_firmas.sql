-- +goose Up
-- Peticiones de firma electrónica de actas de entrega.
CREATE TABLE signature_requests (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    delivery_id       uuid NOT NULL REFERENCES delivery_records (id) ON DELETE CASCADE,
    token_hash        text NOT NULL UNIQUE,
    recipient_email   text NOT NULL,
    status            text NOT NULL DEFAULT 'pendiente' CHECK (status IN ('pendiente', 'firmada', 'caducada', 'anulada')),
    original_sha256   text NOT NULL,
    signer_box        jsonb NOT NULL,
    created_by        uuid,
    created_at        timestamptz NOT NULL,
    expires_at        timestamptz NOT NULL,
    signed_at         timestamptz,
    signer_ip         text NOT NULL DEFAULT '',
    signer_user_agent text NOT NULL DEFAULT '',
    signature_png     bytea,
    final_sha256      text NOT NULL DEFAULT ''
);
-- Una sola petición pendiente por acta.
CREATE UNIQUE INDEX signature_requests_pending_idx ON signature_requests (delivery_id) WHERE status = 'pendiente';
CREATE INDEX signature_requests_delivery_idx ON signature_requests (delivery_id, created_at DESC);

-- +goose Down
DROP TABLE signature_requests;
