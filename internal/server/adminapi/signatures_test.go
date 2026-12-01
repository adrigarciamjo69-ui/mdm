package adminapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mdm/internal/server/auth"
	"mdm/internal/server/notify"
	"mdm/internal/server/store"
)

const testSigBox = `{"page":1,"x":20,"y":100,"w":80,"h":30,"caption_y":134}`

var testPDF = []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")

type sigResp struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Email      string `json:"recipient_email"`
	ExpiresAt  string `json:"expires_at"`
	Signed     bool   `json:"signed"`
	Link       string `json:"link"`
	EmailSent  bool   `json:"email_sent"`
	EmailError string `json:"email_error"`
}

type sentMail struct {
	to []string
	m  notify.Message
}

// captureMail sustituye el envío de correo y deja configurado el SMTP.
func (a *testAPI) captureMail() *[]sentMail {
	a.t.Helper()
	var sent []sentMail
	a.rebuild(func(d *Deps) {
		d.SendEmail = func(_ context.Context, _ notify.SMTP, to []string, m notify.Message) error {
			sent = append(sent, sentMail{to: to, m: m})
			return nil
		}
	})
	a.configureSMTP()
	return &sent
}

func (a *testAPI) configureSMTP() {
	a.t.Helper()
	resp := a.loginAs(auth.RoleAdmin).do("PUT", "/integrations/email", map[string]any{"host": "smtp.ejemplo.es", "port": 587, "security": "starttls",
		"username": "mdm", "password": "clave", "from_address": "mdm@ejemplo.es", "from_name": "MDM"})
	wantStatus(a.t, resp, 200)
}

// confirmedActa crea y confirma un acta de entrega con un portátil.
func (a *testAPI) confirmedActa(op *testClient) (deliveryResp, assetResp) {
	a.t.Helper()
	ana := a.dirUser("e1", "Ana Pérez", "ana@electrans.es")
	lap := a.newAsset(op, map[string]any{"category_id": a.categoryID("Portátil"), "name": "Portátil", "serial": "LAP-0001"})
	d := a.newDelivery(op, map[string]any{"type": "entrega", "user_id": ana.ID.String(), "recipient_dni": "1",
		"items": []map[string]any{{"asset_id": lap.ID}}})
	wantStatus(a.t, op.do("POST", "/deliveries/"+d.ID+"/confirm", nil), 200)
	return d, lap
}

func (c *testClient) postSignature(path string, pdf []byte, email, box string) *http.Response {
	c.api.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if pdf != nil {
		part, _ := mw.CreateFormFile("pdf", "acta.pdf")
		_, _ = part.Write(pdf)
	}
	_ = mw.WriteField("email", email)
	_ = mw.WriteField("box", box)
	mw.Close()
	r := httptest.NewRequest("POST", path, &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	c.authorize(r)
	w := httptest.NewRecorder()
	c.api.handler.ServeHTTP(w, r)
	return w.Result()
}

func tokenOf(link string) string { return strings.TrimPrefix(link, testPublicURL+"/firmar/") }

func TestSignatureRequest_CreateSendsLink(t *testing.T) {
	a := newTestAPI(t)
	sent := a.captureMail()
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	resp := op.postSignature("/deliveries/"+d.ID+"/signature-requests", testPDF, "ana@electrans.es", testSigBox)
	wantStatus(t, resp, 201)
	s := decode[sigResp](t, resp)
	if !strings.HasPrefix(s.Link, testPublicURL+"/firmar/") || len(tokenOf(s.Link)) != 43 || s.Status != "pendiente" || !s.EmailSent || s.Email != "ana@electrans.es" {
		t.Fatalf("%+v", s)
	}
	if len(*sent) != 1 || (*sent)[0].to[0] != "ana@electrans.es" || !strings.Contains((*sent)[0].m.Text, s.Link) {
		t.Fatalf("correo: %+v", *sent)
	}
	got := bodyString(op.do("GET", "/deliveries/"+d.ID+"/signature", nil))
	if strings.Contains(got, tokenOf(s.Link)) || strings.Contains(got, `"link"`) && !strings.Contains(got, `"link":""`) {
		t.Fatalf("el GET no debe volver a mostrar el enlace: %s", got)
	}
	g := decode[sigResp](t, op.do("GET", "/deliveries/"+d.ID+"/signature", nil))
	if g.ID != s.ID || g.Status != "pendiente" || g.Signed {
		t.Fatalf("%+v", g)
	}
}

func TestSignatureRequest_WithoutSMTPStillCreates(t *testing.T) {
	a := newTestAPI(t)
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	resp := op.postSignature("/deliveries/"+d.ID+"/signature-requests", testPDF, "ana@electrans.es", testSigBox)
	wantStatus(t, resp, 201)
	s := decode[sigResp](t, resp)
	if s.EmailSent || s.EmailError == "" || s.Link == "" {
		t.Fatalf("%+v", s)
	}
}

func TestSignatureRequest_Validation(t *testing.T) {
	a := newTestAPI(t)
	a.captureMail()
	op := a.loginAs(auth.RoleOperator)
	ana := a.dirUser("e1", "Ana Pérez", "ana@electrans.es")
	lap := a.newAsset(op, map[string]any{"category_id": a.categoryID("Portátil"), "name": "Portátil", "serial": "LAP-DRAFT"})
	draft := a.newDelivery(op, map[string]any{"type": "entrega", "user_id": ana.ID.String(), "items": []map[string]any{{"asset_id": lap.ID}}})
	wantError(t, op.postSignature("/deliveries/"+draft.ID+"/signature-requests", testPDF, "ana@electrans.es", testSigBox), 409, "conflict")

	d, _ := a.confirmedActa(op)
	p := "/deliveries/" + d.ID + "/signature-requests"
	wantError(t, op.postSignature(p, []byte("no es un pdf"), "ana@electrans.es", testSigBox), 400, "invalid_request")
	wantError(t, op.postSignature(p, nil, "ana@electrans.es", testSigBox), 400, "invalid_request")
	big := append([]byte("%PDF-1.4\n"), make([]byte, 5<<20)...)
	wantError(t, op.postSignature(p, big, "ana@electrans.es", testSigBox), 413, "too_large")
	wantError(t, op.postSignature(p, testPDF, "no-es-correo", testSigBox), 400, "invalid_request")
	wantError(t, op.postSignature(p, testPDF, "", testSigBox), 400, "invalid_request")
	wantError(t, op.postSignature(p, testPDF, "ana@electrans.es", `{"page":0}`), 400, "invalid_request")
	wantError(t, op.postSignature(p, testPDF, "ana@electrans.es", `no json`), 400, "invalid_request")
	wantError(t, op.postSignature("/deliveries/00000000-0000-4000-8000-000000000000/signature-requests", testPDF, "ana@electrans.es", testSigBox), 404, "not_found")
}

func TestSignatureRequest_SecondPendingConflicts(t *testing.T) {
	a := newTestAPI(t)
	a.captureMail()
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	p := "/deliveries/" + d.ID + "/signature-requests"
	wantStatus(t, op.postSignature(p, testPDF, "ana@electrans.es", testSigBox), 201)
	wantError(t, op.postSignature(p, testPDF, "ana@electrans.es", testSigBox), 409, "conflict")
}

func TestSignatureRequest_CancelAndResend(t *testing.T) {
	a := newTestAPI(t)
	sent := a.captureMail()
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	first := decode[sigResp](t, op.postSignature("/deliveries/"+d.ID+"/signature-requests", testPDF, "ana@electrans.es", testSigBox))

	rs := op.do("POST", "/deliveries/"+d.ID+"/signature-requests/"+first.ID+"/resend", nil)
	wantStatus(t, rs, 201)
	second := decode[sigResp](t, rs)
	if second.ID == first.ID || second.Link == first.Link || second.Status != "pendiente" || len(*sent) != 2 {
		t.Fatalf("reenvío: %+v %+v mails=%d", first, second, len(*sent))
	}
	old, err := a.store.SignatureByTokenHash(ctx, auth.HashSecret(tokenOf(first.Link)))
	if err != nil || old.Status != "anulada" {
		t.Fatalf("el enlace viejo debe quedar anulado: %+v %v", old, err)
	}

	c := op.do("POST", "/deliveries/"+d.ID+"/signature-requests/"+second.ID+"/cancel", nil)
	wantStatus(t, c, 200)
	if decode[sigResp](t, c).Status != "anulada" {
		t.Fatal("estado tras anular")
	}
	wantError(t, op.do("POST", "/deliveries/"+d.ID+"/signature-requests/"+second.ID+"/cancel", nil), 409, "conflict")
}

func TestSignatureRequest_Audit(t *testing.T) {
	a := newTestAPI(t)
	a.captureMail()
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	s := decode[sigResp](t, op.postSignature("/deliveries/"+d.ID+"/signature-requests", testPDF, "ana@electrans.es", testSigBox))
	e := a.findAudit("signature.requested")
	if e == nil || !strings.Contains(string(e.Details), "ana@electrans.es") {
		t.Fatalf("auditoría de la petición: %+v", e)
	}
	wantStatus(t, op.do("POST", "/deliveries/"+d.ID+"/signature-requests/"+s.ID+"/cancel", nil), 200)
	if a.findAudit("signature.cancelled") == nil {
		t.Fatal("falta signature.cancelled")
	}
}

func TestSignatureRequest_Permissions(t *testing.T) {
	a := newTestAPI(t)
	a.captureMail()
	op, ro := a.loginAs(auth.RoleOperator), a.loginAs(auth.RoleReadonly)
	d, _ := a.confirmedActa(op)
	p := "/deliveries/" + d.ID
	wantError(t, ro.postSignature(p+"/signature-requests", testPDF, "ana@electrans.es", testSigBox), 403, "forbidden")
	s := decode[sigResp](t, op.postSignature(p+"/signature-requests", testPDF, "ana@electrans.es", testSigBox))
	wantError(t, ro.do("POST", p+"/signature-requests/"+s.ID+"/cancel", nil), 403, "forbidden")
	wantError(t, ro.do("POST", p+"/signature-requests/"+s.ID+"/resend", nil), 403, "forbidden")
	wantStatus(t, ro.do("GET", p+"/signature", nil), 200)
	wantError(t, op.do("GET", "/deliveries/"+d.ID+"/signature/nope", nil), 404, "not_found")
}

func TestSignature_NoRequestIs404(t *testing.T) {
	a := newTestAPI(t)
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	wantError(t, op.do("GET", "/deliveries/"+d.ID+"/signature", nil), 404, "not_found")
	wantError(t, op.do("GET", "/deliveries/"+d.ID+"/signature/file", nil), 404, "not_found")
}

func TestSignatureFile_HeadersAndFinalReplacesOriginal(t *testing.T) {
	a := newTestAPI(t)
	a.captureMail()
	op := a.loginAs(auth.RoleOperator)
	d, _ := a.confirmedActa(op)
	s := decode[sigResp](t, op.postSignature("/deliveries/"+d.ID+"/signature-requests", testPDF, "ana@electrans.es", testSigBox))

	resp := op.do("GET", "/deliveries/"+d.ID+"/signature/file", nil)
	wantStatus(t, resp, 200)
	if resp.Header.Get("Content-Type") != "application/pdf" || resp.Header.Get("X-Frame-Options") != "SAMEORIGIN" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("cabeceras: %v", resp.Header)
	}
	if body := bodyString(resp); body != string(testPDF) {
		t.Fatalf("debe servir el original mientras esté pendiente: %q", body)
	}

	// Firmada: se sirve el PDF final.
	final := append(append([]byte{}, testPDF...), []byte("% firmado\n")...)
	sha, size, err := a.files.Put(ctx, bytes.NewReader(final), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := a.store.SignatureByTokenHash(ctx, auth.HashSecret(tokenOf(s.Link)))
	if _, err := a.store.CompleteSignature(ctx, storeSignInput(req.ID, sha, size)); err != nil {
		t.Fatal(err)
	}
	got := bodyString(op.do("GET", "/deliveries/"+d.ID+"/signature/file", nil))
	if got != string(final) {
		t.Fatalf("debe servir el firmado: %q", got)
	}
	g := decode[sigResp](t, op.do("GET", "/deliveries/"+d.ID+"/signature", nil))
	if g.Status != "firmada" || !g.Signed {
		t.Fatalf("%+v", g)
	}
	_ = time.Now
}

func storeSignInput(id uuid.UUID, sha string, size int64) store.SignInput {
	return store.SignInput{ID: id, Now: time.Now().UTC(), IP: "1.1.1.1", SignaturePNG: []byte("p"), FinalSHA256: sha, Filename: "Acta-firmada.pdf",
		FinalFile: store.File{SHA256: sha, Size: size, OriginalName: "Acta-firmada.pdf", ContentType: "application/pdf", UploadedAt: time.Now().UTC()}}
}
