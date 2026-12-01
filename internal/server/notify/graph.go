package notify

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Direcciones de Microsoft; variables para poder apuntarlas a un servidor de prueba.
var (
	loginBase = "https://login.microsoftonline.com"
	graphBase = "https://graph.microsoft.com/v1.0"
)

const (
	graphTimeout = 30 * time.Second
	// Límite de Graph para un adjunto enviado dentro del propio sendMail.
	graphMaxAttachment = 3 << 20
)

type cachedToken struct {
	value   string
	expires time.Time
}

var graphTokens = struct {
	sync.Mutex
	m map[string]cachedToken
}{m: map[string]cachedToken{}}

func resetGraphTokens() {
	graphTokens.Lock()
	graphTokens.m = map[string]cachedToken{}
	graphTokens.Unlock()
}

// oneLine deja un mensaje de error de Microsoft en una sola línea legible.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\r", " ")), " ")
	if i := strings.Index(s, " Trace ID:"); i > 0 {
		s = s[:i]
	}
	return s
}

// graphToken obtiene (y reutiliza hasta que caduca) el token de aplicación
// con el flujo client credentials.
func graphToken(ctx context.Context, cfg SMTP) (string, error) {
	key := cfg.TenantID + "|" + cfg.ClientID + "|" + cfg.ClientSecret
	graphTokens.Lock()
	if t, ok := graphTokens.m[key]; ok && time.Now().Before(t.expires) {
		graphTokens.Unlock()
		return t.value, nil
	}
	graphTokens.Unlock()

	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {cfg.ClientID}, "client_secret": {cfg.ClientSecret},
		"scope": {"https://graph.microsoft.com/.default"}}
	ctx, cancel := context.WithTimeout(ctx, graphTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginBase+"/"+url.PathEscape(cfg.TenantID)+"/oauth2/v2.0/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("no se puede conectar con Microsoft para obtener el token: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(raw, &tr)
	if resp.StatusCode != http.StatusOK || tr.AccessToken == "" {
		why := oneLine(tr.Description)
		if why == "" {
			why = fmt.Sprintf("respuesta %d", resp.StatusCode)
		}
		return "", fmt.Errorf("Microsoft rechazó las credenciales (tenant, client ID o client secret): %s", why)
	}
	ttl := time.Duration(tr.ExpiresIn)*time.Second - time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	graphTokens.Lock()
	graphTokens.m[key] = cachedToken{value: tr.AccessToken, expires: time.Now().Add(ttl)}
	graphTokens.Unlock()
	return tr.AccessToken, nil
}

type graphAddr struct {
	EmailAddress struct {
		Address string `json:"address"`
		Name    string `json:"name,omitempty"`
	} `json:"emailAddress"`
}

func addr(address, name string) graphAddr {
	var a graphAddr
	a.EmailAddress.Address, a.EmailAddress.Name = address, name
	return a
}

// sendGraph envía el correo con Microsoft Graph (Mail.Send de aplicación).
func sendGraph(ctx context.Context, cfg SMTP, to []string, m Message) error {
	if cfg.TenantID == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return errors.New("falta el tenant, el client ID o el client secret de Microsoft 365")
	}
	body := map[string]any{"contentType": "Text", "content": m.Text}
	if m.HTML != "" {
		body = map[string]any{"contentType": "HTML", "content": m.HTML}
	}
	rcpts := make([]graphAddr, 0, len(to))
	for _, t := range to {
		rcpts = append(rcpts, addr(t, ""))
	}
	msg := map[string]any{"subject": m.Subject, "body": body, "toRecipients": rcpts, "from": addr(cfg.From, cfg.FromName)}
	if a := m.Attachment; a != nil {
		if len(a.Data) > graphMaxAttachment {
			return errors.New("el adjunto supera los 3 MB que admite el envío por Microsoft Graph")
		}
		msg["attachments"] = []map[string]any{{"@odata.type": "#microsoft.graph.fileAttachment", "name": a.Name, "contentType": a.ContentType,
			"contentBytes": base64.StdEncoding.EncodeToString(a.Data)}}
	}
	payload, err := json.Marshal(map[string]any{"message": msg, "saveToSentItems": false})
	if err != nil {
		return err
	}
	token, err := graphToken(ctx, cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, graphTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, graphBase+"/users/"+url.PathEscape(cfg.From)+"/sendMail", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("no se puede conectar con Microsoft Graph: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusAccepted || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	var er struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	_ = json.Unmarshal(raw, &er)
	detail := strings.TrimSpace(er.Error.Code + ": " + oneLine(er.Error.Message))
	if detail == ":" {
		detail = fmt.Sprintf("respuesta %d", resp.StatusCode)
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		// Token válido pero sin permiso: casi siempre falta el consentimiento de administrador.
		graphTokens.Lock()
		delete(graphTokens.m, cfg.TenantID+"|"+cfg.ClientID+"|"+cfg.ClientSecret)
		graphTokens.Unlock()
		return fmt.Errorf("Microsoft Graph denegó el envío (%s). Comprueba que la app tiene el permiso de aplicación Mail.Send con consentimiento de administrador", detail)
	case http.StatusNotFound:
		return fmt.Errorf("Microsoft Graph no encuentra el buzón %s (%s). El remitente debe ser un buzón existente del tenant con licencia Exchange Online", cfg.From, detail)
	}
	return fmt.Errorf("Microsoft Graph no aceptó el mensaje (%s)", detail)
}
