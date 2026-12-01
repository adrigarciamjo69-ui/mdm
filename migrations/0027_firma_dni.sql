-- +goose Up
-- DNI/NIE que escribe el receptor al firmar (parte de la prueba de la firma).
ALTER TABLE signature_requests ADD COLUMN signer_dni text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE signature_requests DROP COLUMN signer_dni;
