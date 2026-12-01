package store_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"mdm/internal/server/store"
	"mdm/internal/server/store/storetest"
)

const sigBox = `{"page":1,"x":20,"y":100,"w":80,"h":30,"caption_y":134}`

type acta struct {
	admin  store.Admin
	id     uuid.UUID
	assets []store.Asset
}

// newActa crea un acta con una línea por activo y las líneas extra indicadas.
func newActa(t *testing.T, s *store.Store, nAssets int, extra []store.HandoverItem, confirm bool) acta {
	t.Helper()
	adm, err := s.AdminByEmail(ctx, "tec@ejemplo.es")
	if err != nil {
		adm, err = s.CreateAdmin(ctx, "tec@ejemplo.es", "x", "operator")
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ApplyDirectorySync(ctx, []store.DirectoryUser{{EntraID: "e1", DisplayName: "Ana Pérez", Email: "ana@ejemplo.es", Enabled: true}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	ana, _ := s.DirectoryUserByEntraID(ctx, "e1")
	a := acta{admin: adm}
	var items []store.HandoverItem
	for i := 0; i < nAssets; i++ {
		as, err := s.CreateAsset(ctx, store.AssetInput{CategoryID: category(t, s, "Portátil"), Name: "Portátil", Serial: "SN-" + uuid.NewString()[:8], Status: store.AssetInStock})
		if err != nil {
			t.Fatal(err)
		}
		a.assets = append(a.assets, as)
		items = append(items, store.HandoverItem{AssetID: &as.ID, Category: "Portátil", Model: "X"})
	}
	items = append(items, extra...)
	h, err := s.CreateHandover(ctx, store.HandoverInput{Type: store.DeliveryEntrega, UserID: ana.ID, RecipientDNI: "1", Date: time.Now(),
		Responsible: "Técnico", CreatedBy: &adm.ID, Items: items})
	if err != nil {
		t.Fatal(err)
	}
	a.id = h.ID
	if confirm {
		if _, err := s.ConfirmHandover(ctx, h.ID, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func newSig(t *testing.T, s *store.Store, a acta, token string) store.SignatureRequest {
	t.Helper()
	r, err := s.CreateSignatureRequest(ctx, store.NewSignature{
		DeliveryID: a.id, Email: "ana@ejemplo.es", TokenHash: token, OriginalSHA256: "orig-" + token,
		OriginalFile: store.File{SHA256: "orig-" + token, Size: 10, OriginalName: "acta.pdf", ContentType: "application/pdf", UploadedAt: time.Now()},
		Box:          json.RawMessage(sigBox), CreatedBy: a.admin.ID, Now: time.Now(), TTL: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatalf("crear petición: %v", err)
	}
	return r
}

func finalOf(token string) store.File {
	return store.File{SHA256: "fin-" + token, Size: 20, OriginalName: "firmada.pdf", ContentType: "application/pdf", UploadedAt: time.Now()}
}

func TestSignature_OnePendingPerDelivery(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	r := newSig(t, s, a, "h1")
	if r.Status != "pendiente" || r.RecipientEmail != "ana@ejemplo.es" || r.CreatedByEmail != "tec@ejemplo.es" {
		t.Fatalf("%+v", r)
	}
	_, err := s.CreateSignatureRequest(ctx, store.NewSignature{DeliveryID: a.id, Email: "x@y.es", TokenHash: "h2", OriginalSHA256: "orig-h2",
		OriginalFile: store.File{SHA256: "orig-h2", UploadedAt: time.Now()}, Box: json.RawMessage(sigBox), CreatedBy: a.admin.ID, Now: time.Now(), TTL: time.Hour})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("segunda pendiente: %v", err)
	}
	if _, err := s.CancelSignatureRequest(ctx, a.id, r.ID); err != nil {
		t.Fatal(err)
	}
	newSig(t, s, a, "h3") // tras anular se puede crear otra
	if _, err := s.CancelSignatureRequest(ctx, a.id, r.ID); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("anular una anulada: %v", err)
	}
}

func TestSignature_RequiresConfirmedDelivery(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, false)
	_, err := s.CreateSignatureRequest(ctx, store.NewSignature{DeliveryID: a.id, Email: "x@y.es", TokenHash: "h", OriginalSHA256: "o",
		OriginalFile: store.File{SHA256: "o", UploadedAt: time.Now()}, Box: json.RawMessage(sigBox), CreatedBy: a.admin.ID, Now: time.Now(), TTL: time.Hour})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("borrador: %v", err)
	}
}

func TestSignature_LookupByTokenAndLatest(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	if _, err := s.LatestSignatureRequest(ctx, a.id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("sin petición: %v", err)
	}
	r := newSig(t, s, a, "hk")
	got, err := s.SignatureByTokenHash(ctx, "hk")
	if err != nil || got.ID != r.ID {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.SignatureByTokenHash(ctx, "otro"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("token inexistente: %v", err)
	}
	if l, err := s.LatestSignatureRequest(ctx, a.id); err != nil || l.ID != r.ID {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestSignature_CompleteIsSingleUse(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	r := newSig(t, s, a, "h1")
	in := store.SignInput{ID: r.ID, Now: time.Now(), IP: "1.2.3.4", UserAgent: "UA", SignaturePNG: []byte("png"), FinalFile: finalOf("h1"), FinalSHA256: "fin-h1", Filename: "Acta-1-firmada.pdf"}
	done, err := s.CompleteSignature(ctx, in)
	if err != nil || done.Status != "firmada" || done.SignerIP != "1.2.3.4" || done.FinalSHA256 != "fin-h1" || done.SignedAt == nil {
		t.Fatalf("%+v %v", done, err)
	}
	if _, err := s.CompleteSignature(ctx, in); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("segunda firma: %v", err)
	}
	docs, _ := s.ListAssetDocuments(ctx, a.assets[0].ID)
	if len(docs) != 1 || docs[0].Filename != "Acta-1-firmada.pdf" || docs[0].SHA256 != "fin-h1" {
		t.Fatalf("documentos: %+v", docs)
	}
}

func TestSignature_CompleteDedupesAssetsAndSkipsLinesWithoutAsset(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, false)
	h, _ := s.HandoverByID(ctx, a.id)
	// Acta con el mismo activo en dos líneas y una línea libre sin activo.
	as := a.assets[0]
	rep, err := s.CreateHandover(ctx, store.HandoverInput{Type: store.DeliveryEntrega, UserID: h.UserID, Date: time.Now(), CreatedBy: &a.admin.ID,
		Items: []store.HandoverItem{{AssetID: &as.ID, Category: "Portátil"}, {AssetID: &as.ID, Category: "Portátil"}, {Category: "Ratón", Model: "Genérico"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmHandover(ctx, rep.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	r := newSig(t, s, acta{admin: a.admin, id: rep.ID}, "hd")
	if _, err := s.CompleteSignature(ctx, store.SignInput{ID: r.ID, Now: time.Now(), SignaturePNG: []byte("p"), FinalFile: finalOf("hd"), FinalSHA256: "fin-hd", Filename: "f.pdf"}); err != nil {
		t.Fatal(err)
	}
	docs, _ := s.ListAssetDocuments(ctx, as.ID)
	if len(docs) != 1 {
		t.Fatalf("debe haber 1 documento y hay %d", len(docs))
	}
}

func TestSignature_CompleteRejectsExpired(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	r := newSig(t, s, a, "h1")
	_, err := s.CompleteSignature(ctx, store.SignInput{ID: r.ID, Now: r.ExpiresAt, SignaturePNG: []byte("p"), FinalFile: finalOf("h1"), FinalSHA256: "fin-h1", Filename: "f.pdf"})
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("en el límite exacto de caducidad: %v", err)
	}
}

func TestSignature_Expire(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	r := newSig(t, s, a, "h1")
	if got, err := s.ExpireSignatureRequests(ctx, r.CreatedAt.Add(time.Hour)); err != nil || len(got) != 0 {
		t.Fatalf("antes de vencer: %+v %v", got, err)
	}
	got, err := s.ExpireSignatureRequests(ctx, r.ExpiresAt.Add(time.Second))
	if err != nil || len(got) != 1 || got[0].ID != r.ID || got[0].Status != "caducada" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ := s.ExpireSignatureRequests(ctx, r.ExpiresAt.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("ya caducada: %+v", got)
	}
}

func TestSignature_FilesSurvivePurge(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	r := newSig(t, s, a, "h1")
	if _, err := s.CompleteSignature(ctx, store.SignInput{ID: r.ID, Now: time.Now(), SignaturePNG: []byte("p"), FinalFile: finalOf("h1"), FinalSHA256: "fin-h1", Filename: "f.pdf"}); err != nil {
		t.Fatal(err)
	}
	orphans, err := s.UnreferencedFiles(ctx, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, sha := range orphans {
		if sha == "orig-h1" || sha == "fin-h1" {
			t.Fatalf("la limpieza borraría %s", sha)
		}
	}
}

func TestDeleteHandover_AnyStatusAndCleansSignatureArtifacts(t *testing.T) {
	s := storetest.New(t)
	a := newActa(t, s, 1, nil, true)
	r := newSig(t, s, a, "del")
	if _, err := s.CompleteSignature(ctx, store.SignInput{ID: r.ID, Now: time.Now(), SignaturePNG: []byte("p"), FinalFile: finalOf("del"), FinalSHA256: "fin-del", Filename: "firmada.pdf"}); err != nil {
		t.Fatal(err)
	}
	// Un documento que no viene de la firma debe sobrevivir.
	if _, err := s.AddAssetDocument(ctx, store.AssetDocument{AssetID: a.assets[0].ID, SHA256: "otro", Filename: "factura.pdf", Size: 5, UploadedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHandover(ctx, a.id); err != nil {
		t.Fatalf("borrar un acta confirmada y firmada: %v", err)
	}
	if _, err := s.HandoverByID(ctx, a.id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("el acta debe desaparecer: %v", err)
	}
	if _, err := s.GetSignatureRequest(ctx, r.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("la petición de firma debe desaparecer: %v", err)
	}
	docs, _ := s.ListAssetDocuments(ctx, a.assets[0].ID)
	if len(docs) != 1 || docs[0].Filename != "factura.pdf" {
		t.Fatalf("solo debe quedar el documento ajeno: %+v", docs)
	}
	// No toca a los activos y no se puede borrar dos veces.
	if as, err := s.AssetByID(ctx, a.assets[0].ID); err != nil || as.Status != store.AssetInUse {
		t.Fatalf("el activo no cambia: %+v %v", as, err)
	}
	if err := s.DeleteHandover(ctx, a.id); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("borrar de nuevo: %v", err)
	}
}

func TestDeleteHandover_CancelledAndDraft(t *testing.T) {
	s := storetest.New(t)
	c := newActa(t, s, 1, nil, true)
	if _, err := s.CancelHandover(ctx, c.id, "prueba"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHandover(ctx, c.id); err != nil {
		t.Fatalf("anulada: %v", err)
	}
	d := newActa(t, s, 1, nil, false)
	if err := s.DeleteHandover(ctx, d.id); err != nil {
		t.Fatalf("borrador: %v", err)
	}
}
