package signing

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // la constancia usa la hora de Madrid aunque la imagen no traiga zonas horarias

	"github.com/go-chi/chi/v5"

	"mdm/internal/server/audit"
	"mdm/internal/server/auth"
	"mdm/internal/server/files"
	"mdm/internal/server/httpx"
	"mdm/internal/server/ratelimit"
	"mdm/internal/server/store"
)

const (
	maxSignaturePNG = 200 << 10
	maxPDF          = 5 << 20
	maxPixels       = 4_000_000
	minInkPixels    = 20
	gone            = "Este enlace ya no es válido."
)

// PublicDeps son las dependencias de la página pública de firma.
type PublicDeps struct {
	Store      *store.Store
	Files      *files.Store
	Audit      *audit.Logger
	Now        func() time.Time
	TrustProxy bool
	// Limiter cuenta las peticiones por IP (todas, no solo las fallidas).
	Limiter *ratelimit.Limiter
}

type public struct{ d PublicDeps }

// NewPublic devuelve el manejador de /api/sign: GET /{token}, GET /{token}/document y POST /{token}.
func NewPublic(d PublicDeps) http.Handler {
	p := &public{d: d}
	r := chi.NewRouter()
	r.Use(p.guard)
	r.Get("/{token}", p.info)
	r.Get("/{token}/document", p.document)
	r.Post("/{token}", p.sign)
	return r
}

func (p *public) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		ip := httpx.ClientIP(r, p.d.TrustProxy)
		if blocked, wait := p.d.Limiter.Blocked(ip); blocked {
			w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
			httpx.WriteError(w, http.StatusTooManyRequests, httpx.CodeRateLimited, "Demasiados intentos. Espera un momento y vuelve a intentarlo.")
			return
		}
		p.d.Limiter.Record(ip)
		next.ServeHTTP(w, r)
	})
}

func (p *public) gone(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusGone, httpx.CodeGone, gone)
}

func (p *public) server(w http.ResponseWriter, r *http.Request, err error) {
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "Ha ocurrido un error inesperado. Inténtalo de nuevo.")
	_ = r
	_ = err
}

// load devuelve la petición vigente del token; si no la hay (inexistente, usada,
// caducada o anulada) responde igual en todos los casos.
func (p *public) load(w http.ResponseWriter, r *http.Request) (store.SignatureRequest, bool) {
	req, err := p.d.Store.SignatureByTokenHash(r.Context(), auth.HashSecret(chi.URLParam(r, "token")))
	if errors.Is(err, store.ErrNotFound) {
		p.gone(w)
		return req, false
	}
	if err != nil {
		p.server(w, r, err)
		return req, false
	}
	if req.Status != store.SignaturePending || !p.d.Now().Before(req.ExpiresAt) {
		p.gone(w)
		return req, false
	}
	return req, true
}

func (p *public) info(w http.ResponseWriter, r *http.Request) {
	req, ok := p.load(w, r)
	if !ok {
		return
	}
	d, err := p.d.Store.HandoverByID(r.Context(), req.DeliveryID)
	if err != nil {
		p.server(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"number": d.Number, "type": d.Type, "recipient_name": d.User.DisplayName,
		"responsible": d.Responsible, "expires_at": req.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (p *public) document(w http.ResponseWriter, r *http.Request) {
	req, ok := p.load(w, r)
	if !ok {
		return
	}
	f, info, err := p.d.Files.Open(req.OriginalSHA256)
	if err != nil {
		p.gone(w)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", `inline; filename="acta.pdf"`)
	h.Set("Content-Length", fmt.Sprint(info.Size()))
	h.Set("X-Frame-Options", "SAMEORIGIN")
	_, _ = io.Copy(w, f)
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// decodeSignature valida la firma: PNG real, pequeño y con trazo.
func decodeSignature(dataURL string) ([]byte, error) {
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		return nil, errors.New("formato de firma no admitido")
	}
	raw, err := base64.StdEncoding.DecodeString(dataURL[len(prefix):])
	if err != nil || len(raw) == 0 || len(raw) > maxSignaturePNG {
		return nil, errors.New("firma no válida o demasiado grande")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width*cfg.Height > maxPixels {
		return nil, errors.New("la firma no es una imagen PNG válida")
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("la firma no es una imagen PNG válida")
	}
	b := img.Bounds()
	ink := 0
	for y := b.Min.Y; y < b.Max.Y && ink < minInkPixels; y++ {
		for x := b.Min.X; x < b.Max.X && ink < minInkPixels; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0x7fff {
				ink++
			}
		}
	}
	if ink < minInkPixels {
		return nil, errors.New("la firma está en blanco")
	}
	return raw, nil
}

func (p *public) sign(w http.ResponseWriter, r *http.Request) {
	req, ok := p.load(w, r)
	if !ok {
		return
	}
	var body struct {
		SignaturePNG string `json:"signature_png"`
		Consent      bool   `json:"consent"`
		DNI          string `json:"dni"`
	}
	if !httpx.DecodeJSON(w, r, 400<<10, &body) {
		return
	}
	if !body.Consent {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "Debes marcar que has leído el documento y estás de acuerdo.")
		return
	}
	d, err := p.d.Store.HandoverByID(r.Context(), req.DeliveryID)
	if err != nil {
		p.server(w, r, err)
		return
	}
	dni, why := checkDNI(body.DNI, d.RecipientDNI)
	if why != "" {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, why)
		return
	}
	sig, err := decodeSignature(body.SignaturePNG)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, httpx.CodeInvalidRequest, "La firma no es válida: "+err.Error()+". Vuelve a firmar.")
		return
	}
	var box Box
	if err := json.Unmarshal(req.SignerBox, &box); err != nil || !box.Valid() {
		p.server(w, r, fmt.Errorf("recuadro guardado no válido: %v", err))
		return
	}
	f, _, err := p.d.Files.Open(req.OriginalSHA256)
	if err != nil {
		p.server(w, r, err)
		return
	}
	original, err := io.ReadAll(io.LimitReader(f, maxPDF+1))
	f.Close()
	if err != nil || len(original) > maxPDF {
		p.server(w, r, fmt.Errorf("leer el PDF original: %v", err))
		return
	}
	now := p.d.Now().UTC()
	ip := httpx.ClientIP(r, p.d.TrustProxy)
	ua := r.UserAgent()
	if len(ua) > 300 {
		ua = ua[:300]
	}
	caption := signatureCaption(now, ip, req.OriginalSHA256, dni)
	final, err := Stamp(original, sig, box, caption)
	if err != nil {
		p.server(w, r, err)
		return
	}
	sha, size, err := p.d.Files.Put(r.Context(), bytes.NewReader(final), maxPDF*2)
	if err != nil {
		p.server(w, r, err)
		return
	}
	name := "Acta-" + unsafeName.ReplaceAllString(d.Number, "_") + "-firmada.pdf"
	_, err = p.d.Store.CompleteSignature(r.Context(), store.SignInput{ID: req.ID, Now: now, IP: ip, UserAgent: ua, DNI: dni, SignaturePNG: sig, FinalSHA256: sha, Filename: name,
		FinalFile: store.File{SHA256: sha, Size: size, OriginalName: name, ContentType: "application/pdf", UploadedAt: now}})
	if errors.Is(err, store.ErrConflict) {
		p.gone(w)
		return
	}
	if err != nil {
		p.server(w, r, err)
		return
	}
	p.d.Audit.Log(r.Context(), audit.Entry{ActorEmail: req.RecipientEmail, Action: audit.SignatureSigned, TargetType: "delivery", TargetID: d.ID.String(), IP: ip,
		Details: map[string]any{"number": d.Number, "email": req.RecipientEmail, "ip": ip, "dni": dni, "user_agent": ua, "original_sha256": req.OriginalSHA256, "final_sha256": sha}})
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"signed_at": now.Format(time.RFC3339)})
}

// localTime pasa la hora a la de la oficina (Madrid) para el texto de constancia.
func localTime(t time.Time) time.Time {
	if loc, err := time.LoadLocation("Europe/Madrid"); err == nil {
		return t.In(loc)
	}
	return t
}

// signatureCaption es la línea de constancia que se estampa junto a la firma del receptor.
func signatureCaption(now time.Time, ip, originalSHA, dni string) string {
	return fmt.Sprintf("Firmado electrónicamente el %s · DNI %s · IP %s · huella %s", localTime(now).Format("02/01/2006 15:04"), dni, ip, originalSHA[:min(16, len(originalSHA))])
}

// normalizeDNI quita espacios y guiones y pasa a mayúsculas.
func normalizeDNI(s string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", ".", "").Replace(s))
}

const dniLetters = "TRWAGMYFPDXBNJZSQVHLCKE"

// validDNI comprueba un DNI (8 cifras y letra) o NIE (X, Y o Z, 7 cifras y letra) con su letra de control.
func validDNI(s string) bool {
	if len(s) != 9 {
		return false
	}
	num := s[:8]
	switch s[0] {
	case 'X':
		num = "0" + s[1:8]
	case 'Y':
		num = "1" + s[1:8]
	case 'Z':
		num = "2" + s[1:8]
	}
	n := 0
	for _, c := range num {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return s[8] == dniLetters[n%23]
}

// checkDNI valida el DNI escrito por el receptor. Si el acta ya lleva DNI, debe
// coincidir con él; si no, debe ser un DNI/NIE con letra de control correcta.
// Devuelve el DNI normalizado o el motivo del rechazo.
func checkDNI(typed, actaDNI string) (string, string) {
	dni := normalizeDNI(typed)
	if dni == "" {
		return "", "Escribe tu DNI o NIE para firmar."
	}
	if want := normalizeDNI(actaDNI); want != "" {
		if dni != want {
			return "", "El DNI no coincide con el del acta. Revísalo; si es correcto, avisa a quien te entregó el material."
		}
		return dni, ""
	}
	if !validDNI(dni) {
		return "", "El DNI o NIE no es válido. Escríbelo con su letra, por ejemplo 12345678Z."
	}
	return dni, ""
}
