package signing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/google/uuid"

	"mdm/internal/server/files"
	"mdm/internal/server/jobs"
	"mdm/internal/server/notify"
	"mdm/internal/server/store"
)

// CopyHandler envía el PDF firmado por correo al receptor y a quien pidió la
// firma (tarea signature.copy; si falla, la cola reintenta).
func CopyHandler(s *store.Store, d *notify.Deliverer, fs *files.Store) jobs.Handler {
	return copyHandler(s, d.SMTP, notify.SendEmail, fs)
}

func copyHandler(s *store.Store, smtp func(context.Context) (notify.SMTP, error),
	send func(context.Context, notify.SMTP, []string, notify.Message) error, fs *files.Store) jobs.Handler {
	return func(ctx context.Context, payload json.RawMessage) error {
		var p struct {
			RequestID string `json:"request_id"`
		}
		if err := json.Unmarshal(payload, &p); err != nil {
			return nil // carga corrupta: reintentar no la arreglaría
		}
		id, err := uuid.Parse(p.RequestID)
		if err != nil {
			return nil
		}
		req, err := s.GetSignatureRequest(ctx, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && req.FinalSHA256 == "") {
			return nil
		}
		if err != nil {
			return err
		}
		d, err := s.HandoverByID(ctx, req.DeliveryID)
		if err != nil {
			return err
		}
		f, _, err := fs.Open(req.FinalSHA256)
		if err != nil {
			return fmt.Errorf("abrir el PDF firmado: %w", err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return err
		}
		cfg, err := smtp(ctx)
		if err != nil {
			return err
		}
		to := []string{req.RecipientEmail}
		if req.CreatedByEmail != "" && req.CreatedByEmail != req.RecipientEmail {
			to = append(to, req.CreatedByEmail)
		}
		m := notify.Message{Event: "signature.signed", Subject: "Acta " + d.Number + " firmada",
			Text:       fmt.Sprintf("El acta %s ha quedado firmada por las dos partes. Te adjuntamos una copia en PDF.\n", d.Number),
			Attachment: &notify.Attachment{Name: "Acta-" + d.Number + "-firmada.pdf", ContentType: "application/pdf", Data: data}}
		return send(ctx, cfg, to, m)
	}
}
