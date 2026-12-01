package signing

import (
	"context"
	"encoding/json"
	"testing"

	"mdm/internal/server/notify"
)

func TestCopyHandler_SendsBothParties(t *testing.T) {
	e := newEnv(t)
	if w := e.sign(e.token, inkPNG(t, 300, 100, true), true); w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var to []string
	var got notify.Message
	h := copyHandler(e.s, func(context.Context) (notify.SMTP, error) { return notify.SMTP{}, nil },
		func(_ context.Context, _ notify.SMTP, recipients []string, m notify.Message) error {
			to, got = recipients, m
			return nil
		}, e.fs)
	payload, _ := json.Marshal(map[string]string{"request_id": e.req.ID.String()})
	if err := h(context.Background(), payload); err != nil {
		t.Fatal(err)
	}
	if len(to) != 2 || to[0] != "ana@ejemplo.es" || to[1] != "tec@ejemplo.es" {
		t.Fatalf("destinatarios: %v", to)
	}
	if got.Attachment == nil || string(got.Attachment.Data[:5]) != "%PDF-" || got.Attachment.ContentType != "application/pdf" {
		t.Fatalf("adjunto: %+v", got.Attachment)
	}
}

func TestCopyHandler_SMTPErrorRetries(t *testing.T) {
	e := newEnv(t)
	e.sign(e.token, inkPNG(t, 300, 100, true), true)
	h := copyHandler(e.s, func(context.Context) (notify.SMTP, error) { return notify.SMTP{}, context.DeadlineExceeded },
		nil, e.fs)
	payload, _ := json.Marshal(map[string]string{"request_id": e.req.ID.String()})
	if err := h(context.Background(), payload); err == nil {
		t.Fatal("un fallo de correo debe devolver error para que la cola reintente")
	}
}
