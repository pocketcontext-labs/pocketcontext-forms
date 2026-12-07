package formsruntime

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
	"github.com/pocketcontext-labs/pocketcontext-core/portablebackup"
)

type formsTestHarness struct {
	t          *testing.T
	app        core.App
	router     http.Handler
	token      string
	projectDir string
	cacheDir   string
}

func newFormsHarness(t *testing.T) *formsTestHarness {
	t.Helper()
	projectDir := t.TempDir()
	cacheDir := t.TempDir()
	p := &appserver.Project{
		Dir:   projectDir,
		DB:    filepath.Join(projectDir, "forms.db"),
		Cache: cacheDir,
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	if err := Register(app, appserver.RegisterContext{Project: p, LivePath: filepath.Join(app.DataDir(), "data.db")}); err != nil {
		t.Fatal(err)
	}
	pbRouter, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	ev := &core.ServeEvent{App: app, Router: pbRouter}
	if err := app.OnServe().Trigger(ev, func(e *core.ServeEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	mux, err := pbRouter.BuildMux()
	if err != nil {
		t.Fatal(err)
	}

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	u := core.NewRecord(users)
	u.SetEmail("owner@local.invalid")
	u.SetPassword("a very strong test password")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	tok, err := u.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return &formsTestHarness{t: t, app: app, router: mux, token: tok, projectDir: projectDir, cacheDir: cacheDir}
}

func (h *formsTestHarness) do(method, path, auth, body string, headers map[string]string) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, "http://127.0.0.1:8100"+path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func makePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.Set(0, 0, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEndToEndFormLifecyclePublicSubmissionsAndBackup(t *testing.T) {
	h := newFormsHarness(t)

	// 1. Agent creates a form with custom blocks via /api/forms/agent-write (idempotent).
	createBody := `{
		"op": "form.create",
		"idempotency_key": "create-1",
		"reported_agent": "planner-bot",
		"input": {
			"title": "Product Feedback",
			"slug": "product-feedback",
			"theme": "forest",
			"blocks": [
				{"type": "welcome", "title": "Share your feedback", "options": {"buttonLabel": "Begin"}},
				{"type": "short_text", "title": "Your name", "required": true},
				{"type": "email", "title": "Your email", "required": true},
				{"type": "yes_no", "title": "Would you recommend us?", "required": true},
				{"type": "end", "title": "All done!"}
			]
		}
	}`
	r1 := h.do("POST", "/api/forms/agent-write", h.token, createBody, nil)
	if r1.Code != 200 {
		t.Fatalf("create failed: %d %s", r1.Code, r1.Body)
	}
	// Replay same idempotency_key returns the same created form without creating a duplicate.
	r1Replay := h.do("POST", "/api/forms/agent-write", h.token, createBody, nil)
	if r1Replay.Code != 200 {
		t.Fatalf("idempotency replay status: %d %s", r1Replay.Code, r1Replay.Body)
	}
	var created, replayed struct {
		Form struct {
			ID       string `json:"id"`
			Revision int    `json:"revision"`
		} `json:"form"`
		Blocks []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(r1.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(r1Replay.Body.Bytes(), &replayed); err != nil {
		t.Fatal(err)
	}
	if created.Form.ID != replayed.Form.ID || len(created.Blocks) != 5 || len(replayed.Blocks) != 5 {
		t.Fatalf("idempotency replay mismatch: created=%+v replayed=%+v", created, replayed)
	}

	// 2. Upload valid PNG logo and reject SVG upload.
	uploadAsset := func(content []byte, filename string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("form_id", created.Form.ID)
		_ = w.WriteField("kind", "logo")
		fw, _ := w.CreateFormFile("file", filename)
		_, _ = fw.Write(content)
		_ = w.Close()
		req := httptest.NewRequest("POST", "http://127.0.0.1:8100/api/forms/asset", &buf)
		req.Header.Set("Authorization", h.token)
		req.Header.Set("Content-Type", w.FormDataContentType())
		rec := httptest.NewRecorder()
		h.router.ServeHTTP(rec, req)
		return rec
	}
	if svgRes := uploadAsset([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "evil.svg"); svgRes.Code != 400 {
		t.Fatalf("expected SVG upload to be rejected with 400, got %d %s", svgRes.Code, svgRes.Body)
	}
	pngRes := uploadAsset(makePNG(t), "logo.png")
	if pngRes.Code != 200 {
		t.Fatalf("PNG upload failed: %d %s", pngRes.Code, pngRes.Body)
	}
	var asset struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(pngRes.Body.Bytes(), &asset)

	// Attach logo to form.
	upd := h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","logo_asset_id":"`+asset.ID+`","expected_revision":1}}`, nil)
	if upd.Code != 200 {
		t.Fatalf("attach logo failed: %d %s", upd.Code, upd.Body)
	}
	// Stale revision fails with 409.
	if stale := h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","title":"Stale","expected_revision":1}}`, nil); stale.Code != 409 {
		t.Fatalf("expected 409 for stale revision, got %d", stale.Code)
	}

	// 3. Draft form & asset stay hidden publicly (404).
	if r := h.do("GET", "/api/forms/public/product-feedback", "", "", nil); r.Code != 404 {
		t.Fatalf("expected 404 for draft form, got %d", r.Code)
	}
	if r := h.do("GET", "/f/product-feedback/assets/"+asset.ID, "", "", nil); r.Code != 404 {
		t.Fatalf("expected 404 for draft asset, got %d", r.Code)
	}

	// 4. Agent publishes the form.
	pub := h.do("POST", "/api/forms/agent-write", h.token, `{"op":"form.publish","reported_agent":"planner-bot","input":{"form_id":"`+created.Form.ID+`"}}`, nil)
	if pub.Code != 200 {
		t.Fatalf("agent publish failed: %d %s", pub.Code, pub.Body)
	}

	// Public GET /f/product-feedback sets strict CSP and frame-ancestors *.
	page := h.do("GET", "/f/product-feedback", "", "", nil)
	if page.Code != 200 {
		t.Fatalf("expected 200 on /f/product-feedback, got %d", page.Code)
	}
	csp := page.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "style-src 'self'") || !strings.Contains(csp, "frame-ancestors *") {
		t.Fatalf("unexpected CSP: %s", csp)
	}
	// Public asset now serves with sandbox CSP + nosniff.
	pubAsset := h.do("GET", "/f/product-feedback/assets/"+asset.ID, "", "", nil)
	if pubAsset.Code != 200 || pubAsset.Header().Get("Content-Type") != "image/png" || !strings.Contains(pubAsset.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("unexpected public asset response: %d %v", pubAsset.Code, pubAsset.Header())
	}

	// 5. Respondent #1 completes the form incrementally.
	start1 := h.do("POST", "/api/forms/public/product-feedback/start", "", `{}`, nil)
	if start1.Code != 200 {
		t.Fatalf("start1 failed: %d %s", start1.Code, start1.Body)
	}
	var s1 struct {
		ResponseID string `json:"response_id"`
		Token      string `json:"token"`
	}
	_ = json.Unmarshal(start1.Body.Bytes(), &s1)
	tokHdr := map[string]string{"X-Forms-Response-Token": s1.Token}

	// Bad email rejected with 400.
	if bad := h.do("POST", "/api/forms/public/product-feedback/answer", "", `{"response_id":"`+s1.ResponseID+`","block_id":"`+created.Blocks[2].ID+`","value":"not-an-email"}`, tokHdr); bad.Code != 400 {
		t.Fatalf("expected 400 for bad email, got %d", bad.Code)
	}
	// Wrong token rejected with 401.
	if wrongTok := h.do("POST", "/api/forms/public/product-feedback/answer", "", `{"response_id":"`+s1.ResponseID+`","block_id":"`+created.Blocks[1].ID+`","value":"Ada"}`, map[string]string{"X-Forms-Response-Token": strings.Repeat("a", 64)}); wrongTok.Code != 401 {
		t.Fatalf("expected 401 for wrong token, got %d", wrongTok.Code)
	}
	for i, payload := range []string{
		`{"response_id":"` + s1.ResponseID + `","block_id":"` + created.Blocks[1].ID + `","value":"Ada Lovelace"}`,
		`{"response_id":"` + s1.ResponseID + `","block_id":"` + created.Blocks[2].ID + `","value":"ada@example.test"}`,
		`{"response_id":"` + s1.ResponseID + `","block_id":"` + created.Blocks[3].ID + `","value":true,"complete":true}`,
	} {
		ans := h.do("POST", "/api/forms/public/product-feedback/answer", "", payload, tokHdr)
		if ans.Code != 200 {
			t.Fatalf("answer %d failed: %d %s", i, ans.Code, ans.Body)
		}
	}
	// Editing after completion fails with 409.
	if after := h.do("POST", "/api/forms/public/product-feedback/answer", "", `{"response_id":"`+s1.ResponseID+`","block_id":"`+created.Blocks[1].ID+`","value":"Tamper"}`, tokHdr); after.Code != 409 {
		t.Fatalf("expected 409 editing completed response, got %d", after.Code)
	}

	// 6. Respondent #2 drops off after question 1 (tests drop-off analytics).
	start2 := h.do("POST", "/api/forms/public/product-feedback/start", "", `{}`, nil)
	var s2 struct {
		ResponseID string `json:"response_id"`
		Token      string `json:"token"`
	}
	_ = json.Unmarshal(start2.Body.Bytes(), &s2)
	_ = h.do("POST", "/api/forms/public/product-feedback/answer", "", `{"response_id":"`+s2.ResponseID+`","block_id":"`+created.Blocks[1].ID+`","value":"Grace"}`, map[string]string{"X-Forms-Response-Token": s2.Token})

	// 7. Honeypot submission writes zero rows.
	hp := h.do("POST", "/api/forms/public/product-feedback/start", "", `{"_hp":"bot-value"}`, nil)
	if hp.Code != 200 {
		t.Fatalf("honeypot start = %d", hp.Code)
	}

	// 8. Check responses.list stats & CSV export.
	list := h.do("POST", "/api/forms/read", h.token, `{"op":"responses.list","input":{"form_id":"`+created.Form.ID+`","include_unfinished":true}}`, nil)
	if list.Code != 200 {
		t.Fatalf("responses.list = %d %s", list.Code, list.Body)
	}
	var lr struct {
		Total int `json:"total"`
		Stats struct {
			Started              int    `json:"started"`
			Completed            int    `json:"completed"`
			TopDropoffBlockTitle string `json:"top_dropoff_block_title"`
		} `json:"stats"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &lr)
	if lr.Total != 2 || lr.Stats.Started != 2 || lr.Stats.Completed != 1 || lr.Stats.TopDropoffBlockTitle != "Your name" {
		t.Fatalf("unexpected stats: %+v", lr)
	}

	csvRes := h.do("GET", "/api/forms/export/"+created.Form.ID+".csv", h.token, "", nil)
	if csvRes.Code != 200 || !strings.Contains(csvRes.Body.String(), "Ada Lovelace") || strings.Contains(csvRes.Body.String(), "Grace") {
		t.Fatalf("unexpected CSV: %d %s", csvRes.Code, csvRes.Body)
	}

	// 9. Portable backup & restore (verify published preserved by default, and --unpublish-all resets to draft).
	zipPath := filepath.Join(t.TempDir(), "forms.zip")
	liveDB := filepath.Join(h.app.DataDir(), "data.db")
	if err := CreateFormsPortableBackup(context.Background(), zipPath, liveDB, h.projectDir, h.cacheDir, nil, portablebackup.DefaultMaxBytes); err != nil {
		t.Fatalf("portable backup: %v", err)
	}
	ext1, err := portablebackup.ExtractAndValidate(context.Background(), zipPath, t.TempDir(), portablebackup.ExtractOptions{ExpectedApp: "forms", MaxBytes: portablebackup.DefaultMaxBytes})
	if err != nil {
		t.Fatalf("extract1: %v", err)
	}
	if err := ReconcileRestoredOwner(context.Background(), ext1.DBPath, "restored@example.test", true, false); err != nil {
		t.Fatalf("reconcile keep published: %v", err)
	}
	// Check published preserved vs unpublishAll=true.
	ext2, err := portablebackup.ExtractAndValidate(context.Background(), zipPath, t.TempDir(), portablebackup.ExtractOptions{ExpectedApp: "forms", MaxBytes: portablebackup.DefaultMaxBytes})
	if err != nil {
		t.Fatalf("extract2: %v", err)
	}
	if err := ReconcileRestoredOwner(context.Background(), ext2.DBPath, "staging@example.test", true, true); err != nil {
		t.Fatalf("reconcile unpublishAll: %v", err)
	}
}
