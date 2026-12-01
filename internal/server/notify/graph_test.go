package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

type graphFake struct {
	srv       *httptest.Server
	tokens    atomic.Int32
	sendBody  map[string]any
	sendPath  string
	sendAuth  string
	tokenForm url.Values
	sendCode  int
	sendReply string
}

func newGraphFake(t *testing.T) *graphFake {
	t.Helper()
	f := &graphFake{sendCode: http.StatusAccepted}
	mux := http.NewServeMux()
	mux.HandleFunc("/TENANT/oauth2/v2.0/token", func(w http.ResponseWriter, r *http.Request) {
		f.tokens.Add(1)
		_ = r.ParseForm()
		f.tokenForm = r.PostForm
		if r.PostForm.Get("client_secret") != "s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"invalid_client","error_description":"AADSTS7000215: Invalid client secret provided.\r\nTrace ID: x"}`)
			return
		}
		_, _ = io.WriteString(w, `{"access_token":"TOK","expires_in":3600,"token_type":"Bearer"}`)
	})
	mux.HandleFunc("/users/", func(w http.ResponseWriter, r *http.Request) {
		f.sendPath = r.URL.EscapedPath()
		f.sendAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&f.sendBody)
		w.WriteHeader(f.sendCode)
		_, _ = io.WriteString(w, f.sendReply)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	oldL, oldG := loginBase, graphBase
	loginBase, graphBase = f.srv.URL, f.srv.URL
	resetGraphTokens()
	t.Cleanup(func() { loginBase, graphBase = oldL, oldG; resetGraphTokens() })
	return f
}

func graphCfg() SMTP {
	return SMTP{Mode: "graph", TenantID: "TENANT", ClientID: "CID", ClientSecret: "s3cret", From: "noreply@electrans.es", FromName: "MDM"}
}

func TestGraph_SendsMailWithClientCredentials(t *testing.T) {
	f := newGraphFake(t)
	m := Message{Subject: "Acta", Text: "hola", HTML: "<p>hola</p>", Attachment: &Attachment{Name: "a.pdf", ContentType: "application/pdf", Data: []byte("%PDF-1.4")}}
	if err := SendEmail(context.Background(), graphCfg(), []string{"luis@electrans.es", "ana@electrans.es"}, m); err != nil {
		t.Fatal(err)
	}
	if f.tokenForm.Get("grant_type") != "client_credentials" || f.tokenForm.Get("client_id") != "CID" || f.tokenForm.Get("scope") != "https://graph.microsoft.com/.default" {
		t.Errorf("petición de token: %v", f.tokenForm)
	}
	if f.sendPath != "/users/noreply@electrans.es/sendMail" && f.sendPath != "/users/noreply%40electrans.es/sendMail" {
		t.Errorf("ruta: %s", f.sendPath)
	}
	if f.sendAuth != "Bearer TOK" {
		t.Errorf("autorización: %q", f.sendAuth)
	}
	msg := f.sendBody["message"].(map[string]any)
	if msg["subject"] != "Acta" || msg["body"].(map[string]any)["contentType"] != "HTML" {
		t.Errorf("mensaje: %v", msg)
	}
	if got := len(msg["toRecipients"].([]any)); got != 2 {
		t.Errorf("destinatarios: %d", got)
	}
	att := msg["attachments"].([]any)[0].(map[string]any)
	if att["name"] != "a.pdf" || att["@odata.type"] != "#microsoft.graph.fileAttachment" || att["contentBytes"] != "JVBERi0xLjQ=" {
		t.Errorf("adjunto: %v", att)
	}
	if f.sendBody["saveToSentItems"] != false {
		t.Errorf("saveToSentItems: %v", f.sendBody["saveToSentItems"])
	}
}

func TestGraph_ReusesTokenUntilItExpires(t *testing.T) {
	f := newGraphFake(t)
	for i := 0; i < 3; i++ {
		if err := SendEmail(context.Background(), graphCfg(), []string{"a@b.es"}, Message{Subject: "x", Text: "y"}); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.tokens.Load(); n != 1 {
		t.Fatalf("tokens pedidos: %d, esperaba 1", n)
	}
}

func TestGraph_BadSecretExplainsWhy(t *testing.T) {
	newGraphFake(t)
	cfg := graphCfg()
	cfg.ClientSecret = "mal"
	err := SendEmail(context.Background(), cfg, []string{"a@b.es"}, Message{Subject: "x", Text: "y"})
	if err == nil || !strings.Contains(err.Error(), "client secret") && !strings.Contains(err.Error(), "Invalid client secret") {
		t.Fatalf("error poco claro: %v", err)
	}
	if strings.Contains(err.Error(), "\n") {
		t.Errorf("el error no debe tener saltos de línea: %q", err)
	}
}

func TestGraph_SendErrorsAreReadable(t *testing.T) {
	f := newGraphFake(t)
	f.sendCode, f.sendReply = http.StatusForbidden, `{"error":{"code":"ErrorAccessDenied","message":"Access is denied. Check credentials and try again."}}`
	err := SendEmail(context.Background(), graphCfg(), []string{"a@b.es"}, Message{Subject: "x", Text: "y"})
	if err == nil || !strings.Contains(err.Error(), "Mail.Send") || !strings.Contains(err.Error(), "ErrorAccessDenied") {
		t.Fatalf("debe orientar sobre el permiso Mail.Send: %v", err)
	}
	f.sendCode, f.sendReply = http.StatusNotFound, `{"error":{"code":"ErrorInvalidUser","message":"The requested user is invalid."}}`
	err = SendEmail(context.Background(), graphCfg(), []string{"a@b.es"}, Message{Subject: "x", Text: "y"})
	if err == nil || !strings.Contains(err.Error(), "buzón") {
		t.Fatalf("debe orientar sobre el buzón: %v", err)
	}
}

func TestGraph_RejectsOversizeAttachmentAndBadAddresses(t *testing.T) {
	newGraphFake(t)
	big := Message{Subject: "x", Text: "y", Attachment: &Attachment{Name: "a.pdf", ContentType: "application/pdf", Data: make([]byte, 3<<20+1)}}
	if err := SendEmail(context.Background(), graphCfg(), []string{"a@b.es"}, big); err == nil || !strings.Contains(err.Error(), "3 MB") {
		t.Errorf("adjunto grande: %v", err)
	}
	if err := SendEmail(context.Background(), graphCfg(), []string{"a@b.es\r\nBcc: x@y.es"}, Message{Subject: "x", Text: "y"}); err == nil {
		t.Error("una dirección con saltos de línea debe rechazarse")
	}
}

func TestGraph_PlainTextWhenNoHTML(t *testing.T) {
	f := newGraphFake(t)
	if err := SendEmail(context.Background(), graphCfg(), []string{"a@b.es"}, Message{Subject: "x", Text: "solo texto"}); err != nil {
		t.Fatal(err)
	}
	b := f.sendBody["message"].(map[string]any)["body"].(map[string]any)
	if b["contentType"] != "Text" || b["content"] != "solo texto" {
		t.Errorf("cuerpo: %v", b)
	}
}
