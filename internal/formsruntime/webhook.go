package formsruntime

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	PocketContextSignatureHeader = "X-PocketContext-Signature"
	PocketContextEventHeader     = "X-PocketContext-Event"
	PocketContextDeliveryHeader  = "X-PocketContext-Delivery"
	maxWebhookSecretBytes        = 1024
)

var (
	// Test-only hooks for loopback webhook delivery verification.
	allowPrivateWebhookForTest bool
	webhookRetryBaseDelay      = 2 * time.Second
)

type WebhookResponseField struct {
	BlockID string `json:"block_id"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	Value   any    `json:"value"`
}

type WebhookResponsePayload struct {
	ID          string                 `json:"id"`
	Status      string                 `json:"status"`
	StartedAt   string                 `json:"started_at,omitempty"`
	CompletedAt string                 `json:"completed_at,omitempty"`
	Answers     map[string]any         `json:"answers"`
	Fields      []WebhookResponseField `json:"fields"`
	Payload     map[string]any         `json:"payload"`
}

func validateWebhookSecret(raw string) error {
	if len(raw) > maxWebhookSecretBytes {
		return errors.New("webhook signing secret is too long (max 1024 bytes)")
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return errors.New("webhook signing secret contains invalid characters")
	}
	return nil
}

func validatePublicWebhookURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return errors.New("webhook URL must be a valid https:// URL")
	}
	if allowPrivateWebhookForTest {
		if u.Scheme != "https" && u.Scheme != "http" {
			return errors.New("webhook URL must be http:// or https://")
		}
		return nil
	}
	if u.Scheme != "https" {
		return errors.New("webhook URL must be a valid https:// URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".localhost") {
		return errors.New("webhook URL must target a public internet host")
	}
	if ip := net.ParseIP(host); ip != nil && isPrivateOrLocalIP(ip) {
		return errors.New("webhook URL cannot target private or loopback IP addresses")
	}
	return nil
}

func isPrivateOrLocalIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

func signWebhookPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func safeWebhookClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				if allowPrivateWebhookForTest {
					return dialer.DialContext(ctx, network, addr)
				}
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil || len(ips) == 0 {
					return nil, errors.New("could not resolve webhook host")
				}
				for _, ip := range ips {
					if isPrivateOrLocalIP(ip.IP) {
						return nil, errors.New("blocked private IP egress")
					}
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
			},
		},
	}
}

func normalizeFieldKey(title string) string {
	var b strings.Builder
	prevUnderscore := true
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevUnderscore = false
		} else if !prevUnderscore && (unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '.') {
			b.WriteByte('_')
			prevUnderscore = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	return strings.Trim(b.String(), "_")
}

func buildWebhookResponsePayload(respID, status, startedAt, completedAt string, answers map[string]any, blocks []*core.Record) WebhookResponsePayload {
	if answers == nil {
		answers = map[string]any{}
	}
	fields := make([]WebhookResponseField, 0, len(blocks))
	flat := map[string]any{}
	for _, blk := range blocks {
		bt := blk.GetString("type")
		if !IsQuestionBlock(bt) {
			continue
		}
		val, ok := answers[blk.Id]
		if !ok {
			continue
		}
		title := blk.GetString("title")
		fields = append(fields, WebhookResponseField{
			BlockID: blk.Id,
			Title:   title,
			Type:    bt,
			Value:   val,
		})
		key := normalizeFieldKey(title)
		if key == "" {
			key = blk.Id
		}
		if _, exists := flat[key]; exists {
			key = key + "_" + blk.Id
		}
		flat[key] = val
	}
	return WebhookResponsePayload{
		ID:          respID,
		Status:      status,
		StartedAt:   startedAt,
		CompletedAt: completedAt,
		Answers:     answers,
		Fields:      fields,
		Payload:     flat,
	}
}

func sanitizeWebhookError(err error, rawURL, secret string) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if rawURL != "" {
		msg = strings.ReplaceAll(msg, rawURL, "[webhook-url]")
	}
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "[redacted]")
	}
	msg = strings.TrimSpace(msg)
	if len(msg) > 240 {
		msg = msg[:240]
	}
	return msg
}

func recordFormWebhookTelemetry(app core.App, formID string, status int, errMsg string) {
	if app == nil || formID == "" {
		return
	}
	rec, err := app.FindRecordById("forms", formID)
	if err != nil {
		return
	}
	rec.Set("webhook_last_status", status)
	rec.Set("webhook_last_error", errMsg)
	rec.Set("webhook_last_delivery_at", nowUTC())
	_ = app.Save(rec)
}

func deliverFormResponseWebhookWithRetry(app core.App, formID, formSlug, formTitle, rawURL, format, secret string, resp WebhookResponsePayload) {
	var status int
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * webhookRetryBaseDelay)
		}
		status, err = sendFormResponseWebhook(rawURL, format, secret, formID, formSlug, formTitle, resp, false)
		if err == nil && status >= 200 && status < 300 {
			break
		}
		if status >= 400 && status < 500 && status != http.StatusTooManyRequests {
			break
		}
	}
	recordFormWebhookTelemetry(app, formID, status, sanitizeWebhookError(err, rawURL, secret))
}

func summarizeResponseFields(fields []WebhookResponseField) string {
	parts := make([]string, 0, 3)
	for _, f := range fields {
		s := strings.TrimSpace(FormatAnswerForCSV(f.Value))
		if s == "" {
			continue
		}
		label := strings.TrimSpace(f.Title)
		if label == "" {
			label = f.BlockID
		}
		parts = append(parts, label+": "+s)
		if len(parts) >= 3 {
			break
		}
	}
	return strings.Join(parts, " · ")
}

func sendFormResponseWebhook(rawURL, format, secret, formID, formSlug, formTitle string, respPayload WebhookResponsePayload, isTest bool) (int, error) {
	if err := validatePublicWebhookURL(rawURL); err != nil {
		return 0, err
	}
	if format == "" || format == "auto" {
		l := strings.ToLower(rawURL)
		switch {
		case strings.Contains(l, "hooks.slack.com"):
			format = "slack"
		case strings.Contains(l, "discord.com/api/webhooks") || strings.Contains(l, "discordapp.com/api/webhooks"):
			format = "discord"
		case strings.Contains(l, "ntfy.sh"):
			format = "ntfy"
		default:
			format = "generic"
		}
	}

	title := fmt.Sprintf("New response on %s (/%s)", formTitle, formSlug)
	summary := summarizeResponseFields(respPayload.Fields)

	var body []byte
	contentType := "application/json"
	switch format {
	case "slack":
		body, _ = json.Marshal(map[string]any{"text": fmt.Sprintf("*%s*\n%s", title, summary)})
	case "discord":
		body, _ = json.Marshal(map[string]any{"content": fmt.Sprintf("**%s**\n%s", title, summary)})
	case "ntfy":
		contentType = "text/plain; charset=utf-8"
		body = []byte(title + "\n" + summary)
	default:
		env := map[string]any{
			"event": "form.response",
			"form": map[string]any{
				"id":    formID,
				"slug":  formSlug,
				"title": formTitle,
			},
			"response": respPayload,
		}
		if isTest {
			env["test"] = true
		}
		body, _ = json.Marshal(env)
	}

	req, err := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "PocketContext-Forms/0.6")
	req.Header.Set(PocketContextEventHeader, "form.response")
	if respPayload.ID != "" {
		req.Header.Set(PocketContextDeliveryHeader, respPayload.ID)
	}
	if secret != "" {
		req.Header.Set(PocketContextSignatureHeader, signWebhookPayload(secret, body))
	}

	resp, err := safeWebhookClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}
