package formsruntime

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFormWebhookSigningRetryAndMCPParity(t *testing.T) {
	h := newFormsHarness(t)

	// 1. Create a form with question blocks via agent/MCP.
	created, err := handleWrite(h.app, "form.create", map[string]any{
		"title": "Enterprise Demo",
		"slug":  "enterprise-demo",
		"blocks": []any{
			map[string]any{"type": "short_text", "title": "Full name", "required": true},
			map[string]any{"type": "email", "title": "Work email", "required": true},
			map[string]any{"type": "short_text", "title": "Company", "required": true},
			map[string]any{"type": "number", "title": "Seat count", "required": true},
		},
	}, "agent", "test-agent", "")
	if err != nil {
		t.Fatalf("form.create: %v", err)
	}
	formMap := created.(map[string]any)["form"].(map[string]any)
	formID := formMap["id"].(string)

	// 2. SSRF rejection when allowPrivateWebhookForTest is false.
	if _, err := handleWrite(h.app, "form.update", map[string]any{
		"form_id":            formID,
		"notify_webhook_url": "http://127.0.0.1:9999/hooks/lead",
	}, "agent", "test-agent", ""); err == nil {
		t.Fatalf("expected SSRF rejection for loopback webhook URL")
	}

	// 3. Configure signed webhook to loopback test receiver.
	prevAllow := allowPrivateWebhookForTest
	prevDelay := webhookRetryBaseDelay
	allowPrivateWebhookForTest = true
	webhookRetryBaseDelay = 10 * time.Millisecond
	t.Cleanup(func() {
		allowPrivateWebhookForTest = prevAllow
		webhookRetryBaseDelay = prevDelay
	})

	const secret = "whsec_forms_flow_test_0123456789abcdef"
	var calls atomic.Int32
	var gotSig, gotEvent, gotDelivery string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		gotSig = r.Header.Get(PocketContextSignatureHeader)
		gotEvent = r.Header.Get(PocketContextEventHeader)
		gotDelivery = r.Header.Get(PocketContextDeliveryHeader)
		gotBody = body
		if n == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	updOut, err := handleWrite(h.app, "form.update", map[string]any{
		"form_id":               formID,
		"notify_webhook_url":    srv.URL + "/hooks/lead",
		"notify_webhook_secret": secret,
		"notify_webhook_format": "generic",
	}, "agent", "test-agent", "")
	if err != nil {
		t.Fatalf("form.update webhook: %v", err)
	}
	updForm := updOut.(map[string]any)["form"].(map[string]any)
	if updForm["webhook_configured"] != true || updForm["webhook_secret_configured"] != true {
		t.Fatalf("expected webhook flags true, got %+v", updForm)
	}
	rawJSON, _ := json.Marshal(updOut)
	if strings.Contains(string(rawJSON), secret) || strings.Contains(string(rawJSON), srv.URL) {
		t.Fatalf("webhook credentials leaked in form response: %s", rawJSON)
	}

	// 4. Test alert via agent/MCP sends signed payload with populated fields & payload map.
	testOut, err := handleWrite(h.app, "form.test_alert", map[string]any{
		"form_id": formID,
	}, "agent", "test-agent", "")
	if err != nil {
		t.Fatalf("form.test_alert: %v", err)
	}
	if testOut.(map[string]any)["ok"] != true {
		t.Fatalf("expected ok=true from form.test_alert, got %+v", testOut)
	}
	if wantSig := signWebhookPayload(secret, gotBody); gotSig != wantSig {
		t.Fatalf("signature mismatch: got %q want %q", gotSig, wantSig)
	}
	if gotEvent != "form.response" || gotDelivery != "test" {
		t.Fatalf("unexpected headers: event=%q delivery=%q", gotEvent, gotDelivery)
	}
	var env map[string]any
	if err := json.Unmarshal(gotBody, &env); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if env["test"] != true {
		t.Fatalf("expected test=true in test alert payload, got %v", env["test"])
	}
	respObj, _ := env["response"].(map[string]any)
	payloadMap, _ := respObj["payload"].(map[string]any)
	if payloadMap["work_email"] != "ada@example.com" || payloadMap["full_name"] != "Ada Lovelace" {
		t.Fatalf("expected normalized fields in response.payload, got %+v", payloadMap)
	}

	// 5. Retry delivery recovers from transient 503 and persists HTTP 202 telemetry.
	blocks, err := findActiveBlocks(h.app, formID)
	if err != nil {
		t.Fatal(err)
	}
	answers := map[string]any{}
	for _, b := range blocks {
		switch b.GetString("title") {
		case "Full name":
			answers[b.Id] = "Elena Rossi"
		case "Work email":
			answers[b.Id] = "elena@northstar.io"
		case "Company":
			answers[b.Id] = "Northstar Labs"
		case "Seat count":
			answers[b.Id] = 80
		}
	}
	livePayload := buildWebhookResponsePayload("resp_live_1", "completed", nowUTC(), nowUTC(), answers, blocks)
	deliverFormResponseWebhookWithRetry(h.app, formID, "enterprise-demo", "Enterprise Demo", srv.URL+"/hooks/lead", "generic", secret, livePayload)
	if calls.Load() != 3 {
		t.Fatalf("expected 1 test + 2 retry attempts = 3, got %d", calls.Load())
	}
	reloaded, err := h.app.FindRecordById("forms", formID)
	if err != nil {
		t.Fatal(err)
	}
	fm := formToMap(reloaded)
	if fm["webhook_last_status"] != http.StatusAccepted || fm["webhook_last_error"] != "" || fm["webhook_last_delivery_at"] == "" {
		t.Fatalf("unexpected telemetry after retry: %+v", fm)
	}
}
