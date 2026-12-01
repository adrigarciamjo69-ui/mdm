package adminapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mdm/internal/server/audit"
	"mdm/internal/server/auth"
	"mdm/internal/server/httpx"
	"mdm/internal/server/notify"
	"mdm/internal/server/signing"
	"mdm/internal/server/store"
)

// maxSignaturePDF es el tamaño máximo del PDF de un acta para firmar.
const maxSignaturePDF = 5 << 20

type signatureJSON struct {
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	Email     string  `json:"recipient_email"`
	CreatedBy string  `json:"created_by"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt string  `json:"expires_at"`
	SignedAt  *string `json:"signed_at"`
	Signed    bool    `json:"signed"`
}

// signatureCreatedJSON añade lo que solo se ve al crear: el enlace y el resultado del correo.
type signatureCreatedJSON struct {
	signatureJSON
	Link       string `json:"link"`
	EmailSent  bool   `json:"email_sent"`
	EmailError string `json:"email_error"`
}

func (a *api) signatureToJSON(r store.SignatureRequest) signatureJSON {
	st := r.Status
	if st == store.SignaturePending && !a.d.Now().Before(r.ExpiresAt) {
		st = store.SignatureExpired
	}
	j := signatureJSON{ID: r.ID.String(), Status: st, Email: r.RecipientEmail, CreatedBy: r.CreatedByEmail,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), ExpiresAt: r.ExpiresAt.UTC().Format(time.RFC3339), Signed: st == store.SignatureSigned}
	if r.SignedAt != nil {
		s := r.SignedAt.UTC().Format(time.RFC3339)
		j.SignedAt = &s
	}
	return j
}

func (a *api) sendEmail(ctx context.Context, cfg notify.SMTP, to []string, m notify.Message) error {
	if a.d.SendEmail != nil {
		return a.d.SendEmail(ctx, cfg, to, m)
	}
	return notify.SendEmail(ctx, cfg, to, m)
}

func (a *api) signatureLink(token string) string { return a.d.PublicURL + "/firmar/" + token }

// mailSignatureLink envía el enlace al receptor. Un fallo no deshace la petición.
func (a *api) mailSignatureLink(ctx context.Context, d store.Handover, r store.SignatureRequest, link string) (bool, string) {
	cfg, err := a.deliverer().SMTP(ctx)
	if err != nil {
		return false, err.Error()
	}
	text := fmt.Sprintf("Hola %s,\n\nTienes pendiente de firma el acta %s. Ábrela, revísala y fírmala desde este enlace:\n\n%s\n\n"+
		"El enlace es personal, sirve una sola vez y caduca el %s.\n", d.User.DisplayName, d.Number, link, r.ExpiresAt.Local().Format("02/01/2006 15:04"))
	m := notify.Message{Event: "signature.request", Subject: "Firma pendiente: acta " + d.Number, Text: text}
	if err := a.sendEmail(ctx, cfg, []string{r.RecipientEmail}, m); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (a *api) auditSignature(r *http.Request, action string, d store.Handover, extra map[string]any) {
	admin := adminFrom(r.Context())
	details := map[string]any{"number": d.Number, "user": d.User.DisplayName}
	for k, v := range extra {
		details[k] = v
	}
	a.d.Audit.Log(r.Context(), audit.Entry{Actor: &admin, Action: action, TargetType: "delivery", TargetID: d.ID.String(), Details: details, IP: a.ip(r)})
}

func newSignatureToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// readSignatureForm lee el multipart: pdf (fichero), email y box (JSON).
func (a *api) readSignatureForm(w http.ResponseWriter, r *http.Request) (pdf []byte, email string, box signing.Box, ok bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSignaturePDF+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		badRequest(w, "Envía el PDF, el correo y el recuadro como multipart/form-data.")
		return
	}
	var rawBox string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			badRequest(w, "La subida se interrumpió antes de terminar. Vuelve a intentarlo.")
			return
		}
		switch part.FormName() {
		case "pdf":
			pdf, err = io.ReadAll(io.LimitReader(part, maxSignaturePDF+1))
			if err != nil {
				badRequest(w, "La subida se interrumpió antes de terminar. Vuelve a intentarlo.")
				return
			}
			if len(pdf) > maxSignaturePDF {
				httpx.WriteError(w, http.StatusRequestEntityTooLarge, httpx.CodeTooLarge, "El PDF supera los 5 MB.")
				return
			}
		case "email":
			b, _ := io.ReadAll(io.LimitReader(part, 512))
			email = strings.TrimSpace(string(b))
		case "box":
			b, _ := io.ReadAll(io.LimitReader(part, 1024))
			rawBox = string(b)
		}
	}
	if len(pdf) == 0 || !strings.HasPrefix(string(pdf[:min(len(pdf), 5)]), "%PDF-") {
		badRequest(w, "El fichero debe ser un PDF.")
		return
	}
	if !validEmail(email) {
		badRequest(w, "Escribe un correo válido para el receptor.")
		return
	}
	if err := json.Unmarshal([]byte(rawBox), &box); err != nil || !box.Valid() {
		badRequest(w, "No se ha podido localizar el recuadro de firma en el PDF.")
		return
	}
	return pdf, email, box, true
}

func (a *api) createSignatureRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	d, err := a.d.Store.HandoverByID(r.Context(), id)
	if err != nil {
		a.deliveryError(w, r, err)
		return
	}
	if a.d.Files == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, httpx.CodeUnavailable, "El servidor no tiene configurado el almacenamiento de ficheros.")
		return
	}
	pdf, email, box, ok := a.readSignatureForm(w, r)
	if !ok {
		return
	}
	rawBox, _ := json.Marshal(box)
	sha, size, err := a.d.Files.Put(r.Context(), strings.NewReader(string(pdf)), maxSignaturePDF)
	if err != nil {
		httpx.WriteError(w, http.StatusInsufficientStorage, httpx.CodeUnavailable, "No se ha podido guardar el PDF: puede que no quede espacio en el disco del servidor.")
		return
	}
	a.startSignature(w, r, d, email, rawBox, store.File{SHA256: sha, Size: size, OriginalName: "acta-" + d.Number + ".pdf", ContentType: "application/pdf", UploadedAt: a.d.Now().UTC()})
}

// startSignature crea la petición con el PDF ya guardado, envía el correo y responde 201.
func (a *api) startSignature(w http.ResponseWriter, r *http.Request, d store.Handover, email string, box json.RawMessage, file store.File) {
	token, err := newSignatureToken()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	admin := adminFrom(r.Context())
	file.UploadedBy = &admin.ID
	req, err := a.d.Store.CreateSignatureRequest(r.Context(), store.NewSignature{DeliveryID: d.ID, Email: email, TokenHash: auth.HashSecret(token),
		OriginalSHA256: file.SHA256, OriginalFile: file, Box: box, CreatedBy: admin.ID, Now: a.d.Now().UTC(), TTL: signing.RequestTTL})
	switch {
	case errors.Is(err, store.ErrConflict):
		conflict(w, "El acta debe estar confirmada y no tener ya una petición de firma pendiente.")
		return
	case errors.Is(err, store.ErrNotFound):
		notFound(w, "Esta acta ya no existe.")
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	link := a.signatureLink(token)
	sent, mailErr := a.mailSignatureLink(r.Context(), d, req, link)
	a.auditSignature(r, audit.SignatureRequested, d, map[string]any{"email": email, "email_sent": sent})
	httpx.WriteJSON(w, http.StatusCreated, signatureCreatedJSON{signatureJSON: a.signatureToJSON(req), Link: link, EmailSent: sent, EmailError: mailErr})
}

func (a *api) getSignature(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	req, err := a.d.Store.LatestSignatureRequest(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w, "Esta acta no tiene ninguna petición de firma.")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, a.signatureToJSON(req))
}

func (a *api) cancelSignatureRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	rid, ok := pathID(w, r, "rid")
	if !ok {
		return
	}
	d, err := a.d.Store.HandoverByID(r.Context(), id)
	if err != nil {
		a.deliveryError(w, r, err)
		return
	}
	req, err := a.d.Store.CancelSignatureRequest(r.Context(), id, rid)
	switch {
	case errors.Is(err, store.ErrNotFound):
		notFound(w, "Esta petición de firma no existe.")
		return
	case errors.Is(err, store.ErrConflict):
		conflict(w, "Solo se puede anular una petición pendiente.")
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	a.auditSignature(r, audit.SignatureCancelled, d, map[string]any{"email": req.RecipientEmail})
	httpx.WriteJSON(w, http.StatusOK, a.signatureToJSON(req))
}

// resendSignatureRequest anula la petición (si sigue pendiente) y crea otra con enlace nuevo
// reutilizando el PDF original ya guardado.
func (a *api) resendSignatureRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	rid, ok := pathID(w, r, "rid")
	if !ok {
		return
	}
	d, err := a.d.Store.HandoverByID(r.Context(), id)
	if err != nil {
		a.deliveryError(w, r, err)
		return
	}
	old, err := a.d.Store.SignatureRequestByID(r.Context(), id, rid)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w, "Esta petición de firma no existe.")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if old.Status == store.SignatureSigned {
		conflict(w, "Esta acta ya está firmada.")
		return
	}
	if old.Status == store.SignaturePending {
		if _, err := a.d.Store.CancelSignatureRequest(r.Context(), id, rid); err != nil && !errors.Is(err, store.ErrConflict) {
			a.serverError(w, r, err)
			return
		}
		a.auditSignature(r, audit.SignatureCancelled, d, map[string]any{"email": old.RecipientEmail, "reason": "reenvío"})
	}
	file, err := a.d.Store.GetFile(r.Context(), old.OriginalSHA256)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.startSignature(w, r, d, old.RecipientEmail, old.SignerBox, file)
}

// signatureFile sirve el PDF firmado si lo hay y, si no, el original.
func (a *api) signatureFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	req, err := a.d.Store.LatestSignatureRequest(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFound(w, "Esta acta no tiene ninguna petición de firma.")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	sha := req.OriginalSHA256
	if req.Status == store.SignatureSigned && req.FinalSHA256 != "" {
		sha = req.FinalSHA256
	}
	f, info, err := a.d.Files.Open(sha)
	if err != nil {
		notFound(w, "El PDF ya no está en el servidor.")
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", `inline; filename="acta.pdf"`)
	h.Set("Content-Length", fmt.Sprint(info.Size()))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	_, _ = io.Copy(w, f)
}
