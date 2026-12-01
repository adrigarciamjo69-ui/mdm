package signing

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"mdm/internal/server/audit"
	"mdm/internal/server/auth"
	"mdm/internal/server/files"
	"mdm/internal/server/ratelimit"
	"mdm/internal/server/store"
	"mdm/internal/server/store/storetest"
)

var bg = context.Background()

type env struct {
	t       *testing.T
	s       *store.Store
	fs      *files.Store
	h       http.Handler
	now     time.Time
	token   string
	req     store.SignatureRequest
	assetID uuid.UUID
	admin   store.Admin
}

// inkPNG devuelve un PNG con un trazo opaco (y transparente alrededor).
func inkPNG(t *testing.T, w, h int, ink bool) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if ink {
		for x := 5; x < w-5; x++ {
			for y := h/2 - 2; y < h/2+2; y++ {
				img.Set(x, y, color.NRGBA{A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func newEnv(t *testing.T) *env { return newEnvDNI(t, "1") }

// newEnvDNI crea el entorno con un acta cuyo DNI es actaDNI (vacío = sin DNI).
func newEnvDNI(t *testing.T, actaDNI string) *env {
	t.Helper()
	s := storetest.New(t)
	fs := files.New(t.TempDir(), 0)
	e := &env{t: t, s: s, fs: fs, now: time.Now().UTC().Truncate(time.Second)}
	adm, err := s.CreateAdmin(bg, "tec@ejemplo.es", "x", "operator")
	if err != nil {
		t.Fatal(err)
	}
	e.admin = adm
	if err := s.ApplyDirectorySync(bg, []store.DirectoryUser{{EntraID: "e1", DisplayName: "Ana Pérez", Email: "ana@ejemplo.es", Enabled: true}}, e.now); err != nil {
		t.Fatal(err)
	}
	ana, _ := s.DirectoryUserByEntraID(bg, "e1")
	cat, _ := s.CategoryByName(bg, "Portátil")
	as, err := s.CreateAsset(bg, store.AssetInput{CategoryID: cat.ID, Name: "Portátil", Serial: "SN-1", Status: store.AssetInStock})
	if err != nil {
		t.Fatal(err)
	}
	e.assetID = as.ID
	h, err := s.CreateHandover(bg, store.HandoverInput{Type: store.DeliveryEntrega, UserID: ana.ID, RecipientDNI: actaDNI, Date: e.now, Responsible: "Técnico",
		CreatedBy: &adm.ID, Items: []store.HandoverItem{{AssetID: &as.ID, Category: "Portátil"}, {AssetID: &as.ID, Category: "Portátil"}, {Category: "Ratón"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmHandover(bg, h.ID, e.now); err != nil {
		t.Fatal(err)
	}
	pdf := fixture(t)
	sha, size, err := fs.Put(bg, bytes.NewReader(pdf), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	e.token = "tok-" + uuid.NewString()
	box := json.RawMessage(`{"page":2,"x":20,"y":100,"w":80,"h":30,"caption_y":134}`)
	e.req, err = s.CreateSignatureRequest(bg, store.NewSignature{DeliveryID: h.ID, Email: "ana@ejemplo.es", TokenHash: auth.HashSecret(e.token), OriginalSHA256: sha,
		OriginalFile: store.File{SHA256: sha, Size: size, OriginalName: "acta.pdf", ContentType: "application/pdf", UploadedAt: e.now}, Box: box, CreatedBy: adm.ID, Now: e.now, TTL: RequestTTL})
	if err != nil {
		t.Fatal(err)
	}
	e.rebuild(func(d *PublicDeps) {})
	return e
}

func (e *env) rebuild(mod func(*PublicDeps)) {
	d := PublicDeps{Store: e.s, Files: e.fs, Audit: audit.New(e.s), Now: func() time.Time { return e.now }, Limiter: ratelimit.New(1000, time.Minute, func() time.Time { return e.now })}
	mod(&d)
	e.h = NewPublic(d)
}

func (e *env) do(method, path string, body any) *httptest.ResponseRecorder {
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, path, rd)
	r.RemoteAddr = "198.51.100.7:5555"
	r.Header.Set("User-Agent", "TestBrowser/1.0")
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *env) sign(token string, png string, consent bool) *httptest.ResponseRecorder {
	return e.signAs(token, png, consent, "1")
}

func (e *env) signAs(token, png string, consent bool, dni string) *httptest.ResponseRecorder {
	return e.do("POST", "/"+token, map[string]any{"signature_png": png, "consent": consent, "dni": dni})
}

func TestPublic_GetAndDocument(t *testing.T) {
	e := newEnv(t)
	w := e.do("GET", "/"+e.token, nil)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	var got struct {
		Number        string `json:"number"`
		Type          string `json:"type"`
		RecipientName string `json:"recipient_name"`
		Responsible   string `json:"responsible"`
		ExpiresAt     string `json:"expires_at"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.RecipientName != "Ana Pérez" || got.Type != "entrega" || got.Responsible != "Técnico" || got.ExpiresAt == "" {
		t.Fatalf("%s", w.Body.String())
	}
	d := e.do("GET", "/"+e.token+"/document", nil)
	if d.Code != 200 || d.Header().Get("Content-Type") != "application/pdf" || d.Header().Get("X-Frame-Options") != "SAMEORIGIN" || !bytes.Equal(d.Body.Bytes(), fixture(t)) {
		t.Fatalf("documento: %d %v", d.Code, d.Header())
	}
}

func TestPublic_GoneIsGeneric(t *testing.T) {
	e := newEnv(t)
	want := e.do("GET", "/token-inventado", nil)
	if want.Code != 410 || !strings.Contains(want.Body.String(), `"code":"gone"`) {
		t.Fatalf("inventado: %d %s", want.Code, want.Body.String())
	}
	// Caducado justo en el límite.
	e.now = e.req.ExpiresAt
	exp := e.do("GET", "/"+e.token, nil)
	// Anulado.
	e.now = e.req.CreatedAt
	if _, err := e.s.CancelSignatureRequest(bg, e.req.DeliveryID, e.req.ID); err != nil {
		t.Fatal(err)
	}
	can := e.do("GET", "/"+e.token, nil)
	for name, w := range map[string]*httptest.ResponseRecorder{"caducado": exp, "anulado": can} {
		if w.Code != 410 || w.Body.String() != want.Body.String() {
			t.Errorf("%s: %d %s (esperaba lo mismo que un token inventado: %s)", name, w.Code, w.Body.String(), want.Body.String())
		}
	}
	if d := e.do("GET", "/"+e.token+"/document", nil); d.Code != 410 {
		t.Errorf("documento de un anulado: %d", d.Code)
	}
}

func TestPublic_SignHappyPath(t *testing.T) {
	e := newEnv(t)
	w := e.sign(e.token, inkPNG(t, 300, 100, true), true)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	r, _ := e.s.GetSignatureRequest(bg, e.req.ID)
	if r.SignerDNI != "1" {
		t.Fatalf("DNI guardado: %q", r.SignerDNI)
	}
	if r.Status != "firmada" || r.SignerIP != "198.51.100.7" || r.SignerUserAgent != "TestBrowser/1.0" || r.FinalSHA256 == "" || r.SignedAt == nil {
		t.Fatalf("%+v", r)
	}
	f, _, err := e.fs.Open(r.FinalSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(f)
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) || bytes.Equal(buf.Bytes(), fixture(t)) {
		t.Fatal("el PDF final debe ser distinto del original")
	}
	docs, _ := e.s.ListAssetDocuments(bg, e.assetID)
	if len(docs) != 1 || !strings.HasSuffix(docs[0].Filename, "-firmada.pdf") {
		t.Fatalf("documentos: %+v", docs)
	}
	entries, _, _ := e.s.ListAudit(bg, store.AuditFilter{Page: 1, PerPage: 50})
	found := false
	for _, en := range entries {
		if en.Action == audit.SignatureSigned && strings.Contains(string(en.Details), "198.51.100.7") && strings.Contains(string(en.Details), e.req.OriginalSHA256) && strings.Contains(string(en.Details), `"dni": "1"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("falta signature.signed con IP y huella")
	}
	var jobs int
	_ = e.s.Pool().QueryRow(bg, `SELECT count(*) FROM jobs WHERE kind = 'signature.copy'`).Scan(&jobs)
	if jobs != 1 {
		t.Fatalf("tareas signature.copy: %d", jobs)
	}
	if again := e.do("GET", "/"+e.token, nil); again.Code != 410 {
		t.Fatalf("tras firmar el enlace no vale: %d", again.Code)
	}
}

func TestPublic_SignTwiceOnlyOnce(t *testing.T) {
	e := newEnv(t)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = e.sign(e.token, inkPNG(t, 300, 100, true), true).Code
		}(i)
	}
	wg.Wait()
	ok, gone := 0, 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 410:
			gone++
		}
	}
	if ok != 1 || gone != 1 {
		t.Fatalf("códigos: %v", codes)
	}
	if docs, _ := e.s.ListAssetDocuments(bg, e.assetID); len(docs) != 1 {
		t.Fatalf("documentos: %d", len(docs))
	}
}

func TestPublic_RejectsBadSignature(t *testing.T) {
	e := newEnv(t)
	// Demasiados píxeles (aunque comprima poco) y demasiados bytes (ruido).
	wide := image.NewNRGBA(image.Rect(0, 0, 2100, 2100))
	for i := range wide.Pix {
		wide.Pix[i] = 255
	}
	var wb bytes.Buffer
	_ = png.Encode(&wb, wide)
	noise := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	rand.New(rand.NewSource(1)).Read(noise.Pix)
	var nb bytes.Buffer
	_ = png.Encode(&nb, noise)
	if nb.Len() < maxSignaturePNG {
		t.Fatalf("el PNG de ruido debe pasar de 200 KB y mide %d", nb.Len())
	}
	cases := map[string]*httptest.ResponseRecorder{
		"no es PNG":          e.sign(e.token, "data:image/png;base64,"+base64.StdEncoding.EncodeToString([]byte("hola")), true),
		"sin prefijo":        e.sign(e.token, "hola", true),
		"en blanco":          e.sign(e.token, inkPNG(t, 300, 100, false), true),
		"demasiados píxeles": e.sign(e.token, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(wb.Bytes()), true),
		"demasiados bytes":   e.sign(e.token, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(nb.Bytes()), true),
		"sin conformidad":    e.sign(e.token, inkPNG(t, 300, 100, true), false),
	}
	for name, w := range cases {
		if w.Code != 400 && w.Code != 413 { // 413: el cuerpo ya excede el límite de la petición
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	if w := e.do("GET", "/"+e.token, nil); w.Code != 200 {
		t.Fatalf("el enlace debe seguir valiendo tras un intento rechazado: %d", w.Code)
	}
}

func TestPublic_RateLimited(t *testing.T) {
	e := newEnv(t)
	e.rebuild(func(d *PublicDeps) { d.Limiter = ratelimit.New(3, time.Minute, func() time.Time { return e.now }) })
	for i := 0; i < 3; i++ {
		e.do("GET", "/"+e.token, nil)
	}
	if w := e.do("GET", "/"+e.token, nil); w.Code != 429 {
		t.Fatalf("tras el límite: %d", w.Code)
	}
}

func TestPublic_SignRequiresTheRecipientsDNI(t *testing.T) {
	e := newEnvDNI(t, "12345678Z")
	good := inkPNG(t, 300, 100, true)
	for name, dni := range map[string]string{"vacío": "", "otro": "87654321X", "espacios": "   "} {
		if w := e.signAs(e.token, good, true, dni); w.Code != 400 || !strings.Contains(w.Body.String(), "DNI") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	// Ninguno de los intentos fallidos gasta el enlace.
	if r, _ := e.s.GetSignatureRequest(bg, e.req.ID); r.Status != "pendiente" {
		t.Fatalf("estado tras rechazos: %s", r.Status)
	}
	// Se acepta escrito de otra forma: minúsculas, espacios y guiones.
	if w := e.signAs(e.token, good, true, " 12345678-z "); w.Code != 200 {
		t.Fatalf("DNI normalizado: %d %s", w.Code, w.Body.String())
	}
	if r, _ := e.s.GetSignatureRequest(bg, e.req.ID); r.SignerDNI != "12345678Z" {
		t.Fatalf("DNI guardado normalizado: %q", r.SignerDNI)
	}
}

func TestPublic_SignWithoutDNIInActaValidatesTheLetter(t *testing.T) {
	e := newEnvDNI(t, "")
	good := inkPNG(t, 300, 100, true)
	for name, dni := range map[string]string{"letra mala": "12345678A", "corto": "1234", "NIE mal": "X1234567A", "texto": "hola"} {
		if w := e.signAs(e.token, good, true, dni); w.Code != 400 || !strings.Contains(w.Body.String(), "DNI") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	if w := e.signAs(e.token, good, true, "X1234567L"); w.Code != 200 {
		t.Fatalf("NIE válido: %d %s", w.Code, w.Body.String())
	}
}

func TestSignatureCaption_IncludesDNI(t *testing.T) {
	c := signatureCaption(time.Date(2026, 12, 1, 9, 5, 0, 0, time.UTC), "203.0.113.7", "abcdef0123456789ff", "12345678Z")
	for _, want := range []string{"DNI 12345678Z", "01/12/2026 10:05", "203.0.113.7", "abcdef0123456789"} {
		if !strings.Contains(c, want) {
			t.Errorf("falta %q en %q", want, c)
		}
	}
}
