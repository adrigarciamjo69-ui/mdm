package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"mdm/internal/server/audit"
	"mdm/internal/server/auth"
	"mdm/internal/server/files"
	"mdm/internal/server/store"
	"mdm/internal/server/store/storetest"
)

type signSeed struct {
	s     *store.Store
	h     http.Handler
	token string
	req   store.SignatureRequest
	asset uuid.UUID
	pdf   []byte
}

func seedSignature(t *testing.T) *signSeed {
	t.Helper()
	s := storetest.New(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	dir := t.TempDir()
	pdf, err := os.ReadFile("../signing/testdata/acta.pdf")
	if err != nil {
		t.Fatal(err)
	}
	sha, size, err := files.New(dir, 1<<30).Put(ctx, bytes.NewReader(pdf), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	adm, _ := s.CreateAdmin(ctx, "tec@ejemplo.es", "x", "operator")
	_ = s.ApplyDirectorySync(ctx, []store.DirectoryUser{{EntraID: "e1", DisplayName: "Ana Pérez", Email: "ana@ejemplo.es", Enabled: true}}, now)
	ana, _ := s.DirectoryUserByEntraID(ctx, "e1")
	cat, _ := s.CategoryByName(ctx, "Portátil")
	as, err := s.CreateAsset(ctx, store.AssetInput{CategoryID: cat.ID, Name: "Portátil", Serial: "SN-1", Status: store.AssetInStock})
	if err != nil {
		t.Fatal(err)
	}
	h, err := s.CreateHandover(ctx, store.HandoverInput{Type: store.DeliveryEntrega, UserID: ana.ID, Date: now, CreatedBy: &adm.ID,
		Items: []store.HandoverItem{{AssetID: &as.ID, Category: "Portátil"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmHandover(ctx, h.ID, now); err != nil {
		t.Fatal(err)
	}
	token := "tok-" + uuid.NewString()
	req, err := s.CreateSignatureRequest(ctx, store.NewSignature{DeliveryID: h.ID, Email: "ana@ejemplo.es", TokenHash: auth.HashSecret(token), OriginalSHA256: sha,
		OriginalFile: store.File{SHA256: sha, Size: size, OriginalName: "acta.pdf", ContentType: "application/pdf", UploadedAt: now},
		Box:          json.RawMessage(`{"page":2,"x":20,"y":100,"w":80,"h":30,"caption_y":134}`), CreatedBy: adm.ID, Now: now, TTL: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{PublicURL: "https://mdm.ejemplo.es", FilesDir: dir, DownloadsDir: t.TempDir(), SecretKey: testSecretKey}
	return &signSeed{s: s, h: NewHandler(cfg, s, staticFS, time.Now), token: token, req: req, asset: as.ID, pdf: pdf}
}

func (x *signSeed) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "198.51.100.9:1234"
	w := httptest.NewRecorder()
	x.h.ServeHTTP(w, r)
	return w
}

func inkDataURL(t *testing.T) string {
	img := image.NewNRGBA(image.Rect(0, 0, 300, 100))
	for x := 10; x < 290; x++ {
		for y := 48; y < 52; y++ {
			img.Set(x, y, color.NRGBA{A: 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestSigning_EndToEnd(t *testing.T) {
	x := seedSignature(t)
	doc := x.do("GET", "/api/sign/"+x.token+"/document", "")
	if doc.Code != 200 || doc.Header().Get("X-Frame-Options") != "SAMEORIGIN" || !bytes.Equal(doc.Body.Bytes(), x.pdf) {
		t.Fatalf("documento: %d %v", doc.Code, doc.Header())
	}
	info := x.do("GET", "/api/sign/"+x.token, "")
	if info.Code != 200 || info.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(info.Body.String(), "Ana Pérez") {
		t.Fatalf("info: %d %v %s", info.Code, info.Header(), info.Body.String())
	}
	body, _ := json.Marshal(map[string]any{"signature_png": inkDataURL(t), "consent": true, "dni": "12345678Z"})
	if w := x.do("POST", "/api/sign/"+x.token, string(body)); w.Code != 200 {
		t.Fatalf("firmar: %d %s", w.Code, w.Body.String())
	}
	docs, _ := x.s.ListAssetDocuments(context.Background(), x.asset)
	if len(docs) != 1 || !strings.HasSuffix(docs[0].Filename, "-firmada.pdf") {
		t.Fatalf("documentos del activo: %+v", docs)
	}
	if w := x.do("GET", "/api/sign/"+x.token, ""); w.Code != 410 {
		t.Fatalf("tras firmar: %d", w.Code)
	}
	if w := x.do("GET", "/api/sign/otro", ""); w.Code != 410 {
		t.Fatalf("token inventado: %d", w.Code)
	}
}

func TestSigning_ExpireJobMarksAndAudits(t *testing.T) {
	x := seedSignature(t)
	ctx := context.Background()
	ExpireSignatures(ctx, x.s, audit.New(x.s), x.req.ExpiresAt.Add(time.Minute))
	r, _ := x.s.GetSignatureRequest(ctx, x.req.ID)
	if r.Status != "caducada" {
		t.Fatalf("estado: %s", r.Status)
	}
	entries, _, _ := x.s.ListAudit(ctx, store.AuditFilter{Page: 1, PerPage: 20})
	found := false
	for _, e := range entries {
		if e.Action == audit.SignatureExpired {
			found = true
		}
	}
	if !found {
		t.Fatal("falta signature.expired")
	}
	ExpireSignatures(ctx, x.s, audit.New(x.s), x.req.ExpiresAt.Add(time.Hour)) // idempotente
	if n := countAudit(x.s, audit.SignatureExpired); n != 1 {
		t.Fatalf("auditorías de caducidad: %d", n)
	}
}

func countAudit(s *store.Store, action string) int {
	es, _, _ := s.ListAudit(context.Background(), store.AuditFilter{Page: 1, PerPage: 100})
	n := 0
	for _, e := range es {
		if e.Action == action {
			n++
		}
	}
	return n
}
