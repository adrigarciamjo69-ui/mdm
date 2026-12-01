package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Estados de una petición de firma.
const (
	SignaturePending   = "pendiente"
	SignatureSigned    = "firmada"
	SignatureExpired   = "caducada"
	SignatureCancelled = "anulada"
)

type SignatureRequest struct {
	ID              uuid.UUID
	DeliveryID      uuid.UUID
	RecipientEmail  string
	Status          string
	OriginalSHA256  string
	FinalSHA256     string
	SignerBox       json.RawMessage
	CreatedBy       *uuid.UUID
	CreatedByEmail  string
	CreatedAt       time.Time
	ExpiresAt       time.Time
	SignedAt        *time.Time
	SignerIP        string
	SignerUserAgent string
	SignerDNI       string
}

type NewSignature struct {
	DeliveryID     uuid.UUID
	Email          string
	TokenHash      string
	OriginalSHA256 string
	OriginalFile   File
	Box            json.RawMessage
	CreatedBy      uuid.UUID
	Now            time.Time
	TTL            time.Duration
}

type SignInput struct {
	ID           uuid.UUID
	Now          time.Time
	IP           string
	UserAgent    string
	DNI          string
	SignaturePNG []byte
	FinalFile    File
	FinalSHA256  string
	Filename     string
}

const sigCols = `r.id, r.delivery_id, r.recipient_email, r.status, r.original_sha256, r.final_sha256, r.signer_box, r.created_by,
	COALESCE(ad.email, ''), r.created_at, r.expires_at, r.signed_at, r.signer_ip, r.signer_user_agent, r.signer_dni`
const sigFrom = ` FROM signature_requests r LEFT JOIN admins ad ON ad.id = r.created_by`

func sigDest(r *SignatureRequest) []any {
	return []any{&r.ID, &r.DeliveryID, &r.RecipientEmail, &r.Status, &r.OriginalSHA256, &r.FinalSHA256, &r.SignerBox, &r.CreatedBy,
		&r.CreatedByEmail, &r.CreatedAt, &r.ExpiresAt, &r.SignedAt, &r.SignerIP, &r.SignerUserAgent, &r.SignerDNI}
}

func sigByWhere(ctx context.Context, q Querier, where string, args ...any) (SignatureRequest, error) {
	var r SignatureRequest
	err := q.QueryRow(ctx, `SELECT `+sigCols+sigFrom+` WHERE `+where, args...).Scan(sigDest(&r)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return SignatureRequest{}, ErrNotFound
	}
	return r, err
}

func saveFileTx(ctx context.Context, q Querier, f File) error {
	_, err := q.Exec(ctx,
		`INSERT INTO files (sha256, size, original_name, content_type, uploaded_by, uploaded_at) VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (sha256) DO NOTHING`, f.SHA256, f.Size, f.OriginalName, f.ContentType, f.UploadedBy, f.UploadedAt)
	return err
}

// CreateSignatureRequest guarda el PDF original y crea la petición. Devuelve
// ErrConflict si el acta no está confirmada o ya tiene una petición pendiente.
func (s *Store) CreateSignatureRequest(ctx context.Context, n NewSignature) (SignatureRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SignatureRequest{}, err
	}
	defer tx.Rollback(ctx)
	var st string
	err = tx.QueryRow(ctx, `SELECT status FROM delivery_records WHERE id = $1 FOR UPDATE`, n.DeliveryID).Scan(&st)
	if errors.Is(err, pgx.ErrNoRows) {
		return SignatureRequest{}, ErrNotFound
	}
	if err != nil {
		return SignatureRequest{}, err
	}
	if st != DeliveryConfirmed {
		return SignatureRequest{}, ErrConflict
	}
	// Una pendiente vencida que la limpieza aún no ha marcado no debe estorbar.
	if _, err := tx.Exec(ctx, `UPDATE signature_requests SET status = 'caducada' WHERE delivery_id = $1 AND status = 'pendiente' AND expires_at <= $2`,
		n.DeliveryID, n.Now); err != nil {
		return SignatureRequest{}, err
	}
	if err := saveFileTx(ctx, tx, n.OriginalFile); err != nil {
		return SignatureRequest{}, err
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, `INSERT INTO signature_requests (delivery_id, token_hash, recipient_email, original_sha256, signer_box, created_by, created_at, expires_at)
	    VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		n.DeliveryID, n.TokenHash, n.Email, n.OriginalSHA256, []byte(n.Box), n.CreatedBy, n.Now, n.Now.Add(n.TTL)).Scan(&id)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return SignatureRequest{}, ErrConflict
	}
	if err != nil {
		return SignatureRequest{}, err
	}
	r, err := sigByWhere(ctx, tx, `r.id = $1`, id)
	if err != nil {
		return SignatureRequest{}, err
	}
	return r, tx.Commit(ctx)
}

// LatestSignatureRequest devuelve la última petición del acta (ErrNotFound si no hay).
func (s *Store) LatestSignatureRequest(ctx context.Context, deliveryID uuid.UUID) (SignatureRequest, error) {
	return sigByWhere(ctx, s.pool, `r.delivery_id = $1 ORDER BY r.created_at DESC, r.id LIMIT 1`, deliveryID)
}

// SignatureRequestByID devuelve una petición de un acta (ErrNotFound si no es de ella).
func (s *Store) SignatureRequestByID(ctx context.Context, deliveryID, id uuid.UUID) (SignatureRequest, error) {
	return sigByWhere(ctx, s.pool, `r.id = $1 AND r.delivery_id = $2`, id, deliveryID)
}

// GetSignatureRequest devuelve una petición por su id (ErrNotFound si no existe).
func (s *Store) GetSignatureRequest(ctx context.Context, id uuid.UUID) (SignatureRequest, error) {
	return sigByWhere(ctx, s.pool, `r.id = $1`, id)
}

func (s *Store) SignatureByTokenHash(ctx context.Context, hash string) (SignatureRequest, error) {
	return sigByWhere(ctx, s.pool, `r.token_hash = $1`, hash)
}

// CancelSignatureRequest anula una petición pendiente; con otro estado, ErrConflict.
func (s *Store) CancelSignatureRequest(ctx context.Context, deliveryID, id uuid.UUID) (SignatureRequest, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE signature_requests SET status = 'anulada' WHERE id = $1 AND delivery_id = $2 AND status = 'pendiente'`, id, deliveryID)
	if err != nil {
		return SignatureRequest{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, err := sigByWhere(ctx, s.pool, `r.id = $1 AND r.delivery_id = $2`, id, deliveryID); err != nil {
			return SignatureRequest{}, err
		}
		return SignatureRequest{}, ErrConflict
	}
	return sigByWhere(ctx, s.pool, `r.id = $1`, id)
}

// CompleteSignature cierra la petición como firmada, guarda el PDF final, lo
// añade como documento de cada activo del acta y encola el envío de la copia.
// Si la petición ya no está pendiente o ha caducado, ErrConflict.
func (s *Store) CompleteSignature(ctx context.Context, in SignInput) (SignatureRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SignatureRequest{}, err
	}
	defer tx.Rollback(ctx)
	var deliveryID uuid.UUID
	var createdBy *uuid.UUID
	var status string
	var expires time.Time
	err = tx.QueryRow(ctx, `SELECT delivery_id, created_by, status, expires_at FROM signature_requests WHERE id = $1 FOR UPDATE`, in.ID).
		Scan(&deliveryID, &createdBy, &status, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return SignatureRequest{}, ErrNotFound
	}
	if err != nil {
		return SignatureRequest{}, err
	}
	if status != SignaturePending || !in.Now.Before(expires) {
		return SignatureRequest{}, ErrConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE signature_requests SET status = 'firmada', signed_at = $2, signer_ip = $3, signer_user_agent = $4,
	    signature_png = $5, final_sha256 = $6, signer_dni = $7 WHERE id = $1`, in.ID, in.Now, in.IP, in.UserAgent, in.SignaturePNG, in.FinalSHA256, in.DNI); err != nil {
		return SignatureRequest{}, err
	}
	if err := saveFileTx(ctx, tx, in.FinalFile); err != nil {
		return SignatureRequest{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO asset_documents (asset_id, sha256, filename, content_type, size, uploaded_by, uploaded_at)
	    SELECT DISTINCT asset_id, $2, $3, 'application/pdf', $4::bigint, $5::uuid, $6::timestamptz
	    FROM delivery_items WHERE record_id = $1 AND asset_id IS NOT NULL`,
		deliveryID, in.FinalSHA256, in.Filename, in.FinalFile.Size, createdBy, in.Now); err != nil {
		return SignatureRequest{}, err
	}
	if err := EnqueueJob(ctx, tx, NewJob{Kind: "signature.copy", Payload: map[string]string{"request_id": in.ID.String()}, RunAt: in.Now, MaxAttempts: 5}); err != nil {
		return SignatureRequest{}, err
	}
	r, err := sigByWhere(ctx, tx, `r.id = $1`, in.ID)
	if err != nil {
		return SignatureRequest{}, err
	}
	return r, tx.Commit(ctx)
}

// ExpireSignatureRequests marca como caducadas las pendientes vencidas y las devuelve.
func (s *Store) ExpireSignatureRequests(ctx context.Context, now time.Time) ([]SignatureRequest, error) {
	rows, err := s.pool.Query(ctx, `UPDATE signature_requests SET status = 'caducada' WHERE status = 'pendiente' AND expires_at <= $1 RETURNING id`, now)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []SignatureRequest
	for _, id := range ids {
		r, err := sigByWhere(ctx, s.pool, `r.id = $1`, id)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Los PDF de las peticiones (original y final) no se borran en la limpieza de ficheros.
func init() {
	unreferencedFilesQuery += `
		AND NOT EXISTS (SELECT 1 FROM signature_requests q WHERE q.original_sha256 = f.sha256 OR q.final_sha256 = f.sha256)`
}
