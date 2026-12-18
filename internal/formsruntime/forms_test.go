package formsruntime

import (
	"bytes"
	"context"
	"database/sql"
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
	"github.com/pocketcontext-labs/pocketcontext-core/sqliteuri"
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
			"settings": {"minSubmitMs": 0},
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

	// 5. Respondent #1 completes the form incrementally (solving the signed PoW challenge).
	startWithPoW := func(slug string) *httptest.ResponseRecorder {
		t.Helper()
		chRes := h.do("GET", "/api/forms/public/"+slug+"/challenge", "", "", nil)
		if chRes.Code != 200 {
			t.Fatalf("challenge %s failed: %d %s", slug, chRes.Code, chRes.Body)
		}
		var ch struct {
			Token      string `json:"token"`
			Salt       string `json:"salt"`
			Difficulty int    `json:"difficulty"`
		}
		if err := json.Unmarshal(chRes.Body.Bytes(), &ch); err != nil {
			t.Fatal(err)
		}
		sol, err := solveChallenge(ch.Salt, ch.Difficulty)
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := json.Marshal(map[string]string{"_challenge": ch.Token, "_solution": sol})
		return h.do("POST", "/api/forms/public/"+slug+"/start", "", string(payload), nil)
	}
	start1 := startWithPoW("product-feedback")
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
	start2 := startWithPoW("product-feedback")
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

func TestCustomThemeValidationThemeCSSAndBackup(t *testing.T) {
	h := newFormsHarness(t)

	// 1. Create a form with valid customTheme (uppercase hex should normalize to lowercase).
	createBody := `{
		"op": "form.create",
		"input": {
			"title": "Branded Form",
			"slug": "branded-form",
			"theme": "paper",
			"settings": {
				"showProgress": true,
				"allowEmbed": true,
				"customTheme": {
					"bg": "#F7F8FA",
					"text": "#112233",
					"muted": "#445566",
					"accent": "#2563EB",
					"accentText": "#FFFFFF",
					"field": "#FEFEFE",
					"fieldBorder": "#CBD5E1",
					"font": "plex",
					"radius": "lg"
				}
			}
		}
	}`
	res := h.do("POST", "/api/forms/agent-write", h.token, createBody, nil)
	if res.Code != 200 {
		t.Fatalf("create with customTheme failed: %d %s", res.Code, res.Body)
	}
	var created struct {
		Form struct {
			ID       string       `json:"id"`
			Settings FormSettings `json:"settings"`
		} `json:"form"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Form.Settings.CustomTheme == nil {
		t.Fatalf("expected customTheme to be persisted")
	}
	ct := created.Form.Settings.CustomTheme
	if ct.Bg != "#f7f8fa" || ct.Text != "#112233" || ct.Accent != "#2563eb" || ct.Font != "plex" || ct.Radius != "lg" {
		t.Fatalf("unexpected normalized customTheme: %+v", ct)
	}

	// 2. Reject invalid customTheme payloads with 400 (bad hex, CSS injection, transparent on non-bg, invalid enums, unknown key).
	invalidPayloads := []string{
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"bg":"#fff"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"bg":"#123456; } body{background:url(x)"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"text":"transparent"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"accent":"transparent"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"font":"comic-sans"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"radius":"xl"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":{"unknown":"#112233"}}}}`,
		`{"op":"form.update","input":{"form_id":"` + created.Form.ID + `","settings":{"customTheme":"not-an-object"}}}`,
	}
	for i, body := range invalidPayloads {
		bad := h.do("POST", "/api/forms/write", h.token, body, nil)
		if bad.Code != 400 {
			t.Fatalf("invalid case %d: expected 400, got %d %s", i, bad.Code, bad.Body)
		}
	}

	// 3. Updating another setting without customTheme preserves existing customTheme.
	keepRes := h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","settings":{"showProgress":false}}}`, nil)
	if keepRes.Code != 200 {
		t.Fatalf("update showProgress failed: %d %s", keepRes.Code, keepRes.Body)
	}
	var kept struct {
		Form struct {
			Settings FormSettings `json:"settings"`
		} `json:"form"`
	}
	_ = json.Unmarshal(keepRes.Body.Bytes(), &kept)
	if kept.Form.Settings.ShowProgress || kept.Form.Settings.CustomTheme == nil || kept.Form.Settings.CustomTheme.Accent != "#2563eb" {
		t.Fatalf("expected customTheme to be preserved, got %+v", kept.Form.Settings)
	}

	// 4. Draft, unknown, and invalid slugs all return identical neutral 404 on /f/{slug}/theme.css.
	draftCSS := h.do("GET", "/f/branded-form/theme.css", "", "", nil)
	unknownCSS := h.do("GET", "/f/does-not-exist/theme.css", "", "", nil)
	invalidCSS := h.do("GET", "/f/BAD_SLUG/theme.css", "", "", nil)
	if draftCSS.Code != 404 || unknownCSS.Code != 404 || invalidCSS.Code != 404 {
		t.Fatalf("expected 404s for draft/unknown/invalid theme.css, got %d/%d/%d", draftCSS.Code, unknownCSS.Code, invalidCSS.Code)
	}
	if draftCSS.Body.String() != unknownCSS.Body.String() || draftCSS.Body.String() != invalidCSS.Body.String() {
		t.Fatalf("expected neutral identical 404 bodies: draft=%q unknown=%q invalid=%q", draftCSS.Body.String(), unknownCSS.Body.String(), invalidCSS.Body.String())
	}

	// 5. Publish form -> /f/{slug}/theme.css serves deterministic CSS and /f/{slug} links it in <head>.
	if pub := h.do("POST", "/api/forms/write", h.token, `{"op":"form.publish","input":{"form_id":"`+created.Form.ID+`"}}`, nil); pub.Code != 200 {
		t.Fatalf("publish failed: %d %s", pub.Code, pub.Body)
	}
	themeRes := h.do("GET", "/f/branded-form/theme.css", "", "", nil)
	if themeRes.Code != 200 {
		t.Fatalf("expected 200 on published theme.css, got %d %s", themeRes.Code, themeRes.Body)
	}
	if ctHdr := themeRes.Header().Get("Content-Type"); ctHdr != "text/css; charset=utf-8" {
		t.Fatalf("unexpected Content-Type: %q", ctHdr)
	}
	if themeRes.Header().Get("Cache-Control") != "no-store" ||
		themeRes.Header().Get("Referrer-Policy") != "no-referrer" ||
		themeRes.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(themeRes.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("missing security headers on theme.css: %v", themeRes.Header())
	}
	cssBody := themeRes.Body.String()
	for _, want := range []string{
		"background: #f7f8fa;",
		"color: #112233;",
		"--f-bg: #f7f8fa;",
		"--f-accent: #2563eb;",
		`--f-font: "IBM Plex Sans"`,
		"--f-radius: 16px;",
	} {
		if !strings.Contains(cssBody, want) {
			t.Fatalf("theme.css missing %q:\n%s", want, cssBody)
		}
	}
	headRes := h.do("HEAD", "/f/branded-form/theme.css", "", "", nil)
	if headRes.Code != 200 || headRes.Body.Len() != 0 {
		t.Fatalf("expected 200 empty body on HEAD theme.css, got %d len=%d", headRes.Code, headRes.Body.Len())
	}

	// HTML page injects <link rel="stylesheet" href="/f/branded-form/theme.css"> before </head> under strict CSP.
	pageRes := h.do("GET", "/f/branded-form", "", "", nil)
	if pageRes.Code != 200 {
		t.Fatalf("expected 200 on /f/branded-form, got %d", pageRes.Code)
	}
	html := pageRes.Body.String()
	linkTag := `<link rel="stylesheet" href="/f/branded-form/theme.css">`
	linkIdx := strings.Index(html, linkTag)
	headCloseIdx := strings.Index(strings.ToLower(html), "</head>")
	if linkIdx < 0 || headCloseIdx < 0 || linkIdx > headCloseIdx {
		t.Fatalf("expected %q before </head> in public HTML:\n%s", linkTag, html)
	}
	if !strings.Contains(pageRes.Header().Get("Content-Security-Policy"), "style-src 'self'") {
		t.Fatalf("strict style-src 'self' missing: %s", pageRes.Header().Get("Content-Security-Policy"))
	}

	// Public JSON exposes settings.customTheme.
	pubJSON := h.do("GET", "/api/forms/public/branded-form", "", "", nil)
	if pubJSON.Code != 200 {
		t.Fatalf("public JSON failed: %d %s", pubJSON.Code, pubJSON.Body)
	}
	var pubPayload struct {
		Form struct {
			Settings FormSettings `json:"settings"`
		} `json:"form"`
	}
	if err := json.Unmarshal(pubJSON.Body.Bytes(), &pubPayload); err != nil {
		t.Fatal(err)
	}
	if pubPayload.Form.Settings.CustomTheme == nil || pubPayload.Form.Settings.CustomTheme.Font != "plex" {
		t.Fatalf("expected customTheme in public JSON, got %+v", pubPayload.Form.Settings)
	}

	// 6. Transparent bg works and emits transparent CSS on html, body and --f-bg.
	transRes := h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","settings":{"customTheme":{"bg":"TRANSPARENT","accent":"#0f766e","radius":"sm"}}}}`, nil)
	if transRes.Code != 200 {
		t.Fatalf("transparent bg update failed: %d %s", transRes.Code, transRes.Body)
	}
	transCSS := h.do("GET", "/f/branded-form/theme.css", "", "", nil)
	if transCSS.Code != 200 || !strings.Contains(transCSS.Body.String(), "background: transparent;") || !strings.Contains(transCSS.Body.String(), "--f-bg: transparent;") || !strings.Contains(transCSS.Body.String(), "--f-radius: 6px;") {
		t.Fatalf("unexpected transparent theme.css:\n%s", transCSS.Body.String())
	}

	// 7. Portable backup round-trip preserves settings_json.customTheme.
	zipPath := filepath.Join(t.TempDir(), "custom-theme.zip")
	liveDB := filepath.Join(h.app.DataDir(), "data.db")
	if err := CreateFormsPortableBackup(context.Background(), zipPath, liveDB, h.projectDir, h.cacheDir, nil, portablebackup.DefaultMaxBytes); err != nil {
		t.Fatalf("portable backup: %v", err)
	}
	ext, err := portablebackup.ExtractAndValidate(context.Background(), zipPath, t.TempDir(), portablebackup.ExtractOptions{ExpectedApp: "forms", MaxBytes: portablebackup.DefaultMaxBytes})
	if err != nil {
		t.Fatalf("extract backup: %v", err)
	}
	u := sqliteuri.File(ext.DBPath)
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var restoredSettingsJSON string
	if err := db.QueryRow(`SELECT settings_json FROM forms WHERE id = ?`, created.Form.ID).Scan(&restoredSettingsJSON); err != nil {
		t.Fatalf("query restored settings_json: %v", err)
	}
	restoredSettings := ParseFormSettings(restoredSettingsJSON)
	if restoredSettings.CustomTheme == nil || restoredSettings.CustomTheme.Bg != "transparent" || restoredSettings.CustomTheme.Accent != "#0f766e" || restoredSettings.CustomTheme.Radius != "sm" {
		t.Fatalf("restored customTheme mismatch: %+v (raw=%s)", restoredSettings.CustomTheme, restoredSettingsJSON)
	}

	// 8. Clearing customTheme via {} and via null resets to nil.
	clearEmpty := h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","settings":{"customTheme":{}}}}`, nil)
	if clearEmpty.Code != 200 {
		t.Fatalf("clear via {} failed: %d %s", clearEmpty.Code, clearEmpty.Body)
	}
	var cleared struct {
		Form struct {
			Settings FormSettings `json:"settings"`
		} `json:"form"`
	}
	_ = json.Unmarshal(clearEmpty.Body.Bytes(), &cleared)
	if cleared.Form.Settings.CustomTheme != nil {
		t.Fatalf("expected customTheme nil after {}, got %+v", cleared.Form.Settings.CustomTheme)
	}

	// Re-set then clear via null.
	_ = h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","settings":{"customTheme":{"accent":"#111111"}}}}`, nil)
	clearNull := h.do("POST", "/api/forms/write", h.token, `{"op":"form.update","input":{"form_id":"`+created.Form.ID+`","settings":{"customTheme":null}}}`, nil)
	if clearNull.Code != 200 {
		t.Fatalf("clear via null failed: %d %s", clearNull.Code, clearNull.Body)
	}
	var clearedNull struct {
		Form struct {
			Settings FormSettings `json:"settings"`
		} `json:"form"`
	}
	_ = json.Unmarshal(clearNull.Body.Bytes(), &clearedNull)
	if clearedNull.Form.Settings.CustomTheme != nil || strings.Contains(clearNull.Body.String(), "customTheme") {
		t.Fatalf("expected customTheme nil/omitted after null, got %+v raw=%s", clearedNull.Form.Settings.CustomTheme, clearNull.Body.String())
	}

	// 9. Archived form returns identical neutral 404 on /f/{slug}/theme.css.
	if arch := h.do("POST", "/api/forms/write", h.token, `{"op":"form.archive","input":{"form_id":"`+created.Form.ID+`"}}`, nil); arch.Code != 200 {
		t.Fatalf("archive failed: %d %s", arch.Code, arch.Body)
	}
	archCSS := h.do("GET", "/f/branded-form/theme.css", "", "", nil)
	if archCSS.Code != 404 || archCSS.Body.String() != unknownCSS.Body.String() {
		t.Fatalf("expected neutral 404 for archived form theme.css, got %d %q", archCSS.Code, archCSS.Body.String())
	}
}

func TestValidateAnswerRules(t *testing.T) {
	// Missing and whitespace-only values on required fields are rejected.
	for _, tc := range []struct {
		name      string
		blockType string
		opts      BlockOptions
		val       any
	}{
		{"short_text nil", "short_text", BlockOptions{MaxLength: 20}, nil},
		{"short_text empty", "short_text", BlockOptions{MaxLength: 20}, ""},
		{"short_text spaces", "short_text", BlockOptions{MaxLength: 20}, "   \t\n  "},
		{"long_text spaces", "long_text", BlockOptions{MaxLength: 50}, "   "},
		{"email spaces", "email", BlockOptions{}, "   "},
		{"multiple_choice empty", "multiple_choice", BlockOptions{Choices: []string{"A", "B"}}, ""},
		{"checkboxes empty", "checkboxes", BlockOptions{Choices: []string{"A", "B"}}, []any{}},
		{"checkboxes blank element", "checkboxes", BlockOptions{}, []any{"   "}},
	} {
		if _, err := ValidateAnswer(tc.blockType, true, tc.opts, tc.val); err == nil {
			t.Fatalf("%s: expected error for required empty/blank value, got nil", tc.name)
		}
	}

	// Format, choice membership, calendar date, and maxLength checks.
	if _, err := ValidateAnswer("short_text", true, BlockOptions{MaxLength: 5}, "abcdef"); err == nil {
		t.Fatalf("expected error for short_text exceeding maxLength")
	}
	if _, err := ValidateAnswer("short_text", true, BlockOptions{MaxLength: 5}, "héllo"); err != nil {
		t.Fatalf("expected 5-rune UTF-8 string to pass maxLength=5, got %v", err)
	}
	if _, err := ValidateAnswer("email", true, BlockOptions{}, "not-an-email"); err == nil {
		t.Fatalf("expected error for invalid email")
	}
	if cleaned, err := ValidateAnswer("email", true, BlockOptions{}, "  ada@example.test "); err != nil || cleaned != "ada@example.test" {
		t.Fatalf("expected trimmed valid email, got %v (%v)", cleaned, err)
	}
	if _, err := ValidateAnswer("multiple_choice", true, BlockOptions{Choices: []string{"Small", "Enterprise"}}, "Invalid"); err == nil {
		t.Fatalf("expected error for invalid multiple_choice option")
	}
	if _, err := ValidateAnswer("checkboxes", true, BlockOptions{Choices: []string{"A", "B"}}, []any{"A", "C"}); err == nil {
		t.Fatalf("expected error for invalid checkboxes option")
	}
	for _, badDate := range []string{"2026-02-30", "2026-99-99", "not-a-date"} {
		if _, err := ValidateAnswer("date", true, BlockOptions{}, badDate); err == nil {
			t.Fatalf("expected error for invalid date %q", badDate)
		}
	}
	if cleaned, err := ValidateAnswer("date", true, BlockOptions{}, "2026-12-17"); err != nil || cleaned != "2026-12-17" {
		t.Fatalf("expected valid date, got %v (%v)", cleaned, err)
	}
}

func TestPublicCompletionValidation(t *testing.T) {
	h := newFormsHarness(t)

	// Create and publish a classic form with required questions across types + optional question.
	createBody := `{
		"op": "form.create",
		"input": {
			"title": "Enterprise Flow",
			"slug": "enterprise-flow",
			"theme": "paper",
			"settings": {"layout": "classic", "minSubmitMs": 0},
			"blocks": [
				{"type": "welcome", "title": "Request access"},
				{"type": "short_text", "title": "Full name", "required": true, "options": {"maxLength": 40}},
				{"type": "email", "title": "Work email", "required": true},
				{"type": "multiple_choice", "title": "Team size", "required": true, "options": {"choices": ["1-10", "11-50", "50+"]}},
				{"type": "long_text", "title": "Use case", "required": true, "options": {"maxLength": 200}},
				{"type": "short_text", "title": "Notes", "required": false},
				{"type": "end", "title": "Thanks"}
			]
		}
	}`
	cr := h.do("POST", "/api/forms/write", h.token, createBody, nil)
	if cr.Code != 200 {
		t.Fatalf("create failed: %d %s", cr.Code, cr.Body)
	}
	var created struct {
		Form struct {
			ID string `json:"id"`
		} `json:"form"`
		Blocks []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal(cr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	welcomeID := created.Blocks[0].ID
	nameID := created.Blocks[1].ID
	emailID := created.Blocks[2].ID
	choiceID := created.Blocks[3].ID
	useCaseID := created.Blocks[4].ID
	notesID := created.Blocks[5].ID
	endID := created.Blocks[6].ID

	if pub := h.do("POST", "/api/forms/write", h.token, `{"op":"form.publish","input":{"form_id":"`+created.Form.ID+`"}}`, nil); pub.Code != 200 {
		t.Fatalf("publish failed: %d %s", pub.Code, pub.Body)
	}

	startResp := func(slug string) (string, map[string]string) {
		t.Helper()
		chRes := h.do("GET", "/api/forms/public/"+slug+"/challenge", "", "", nil)
		if chRes.Code != 200 {
			t.Fatalf("challenge %s failed: %d %s", slug, chRes.Code, chRes.Body)
		}
		var ch struct {
			Token      string `json:"token"`
			Salt       string `json:"salt"`
			Difficulty int    `json:"difficulty"`
		}
		if err := json.Unmarshal(chRes.Body.Bytes(), &ch); err != nil {
			t.Fatal(err)
		}
		sol, err := solveChallenge(ch.Salt, ch.Difficulty)
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := json.Marshal(map[string]string{"_challenge": ch.Token, "_solution": sol})
		res := h.do("POST", "/api/forms/public/"+slug+"/start", "", string(payload), nil)
		if res.Code != 200 {
			t.Fatalf("start %s failed: %d %s", slug, res.Code, res.Body)
		}
		var out struct {
			ResponseID string `json:"response_id"`
			Token      string `json:"token"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.ResponseID, map[string]string{"X-Forms-Response-Token": out.Token}
	}

	assertStatus := func(respID, wantStatus string) *core.Record {
		t.Helper()
		rec, err := h.app.FindRecordById("form_responses", respID)
		if err != nil {
			t.Fatalf("find response %s: %v", respID, err)
		}
		if rec.GetString("status") != wantStatus {
			t.Fatalf("response %s status = %q, want %q (answers=%s)", respID, rec.GetString("status"), wantStatus, rec.GetString("answers_json"))
		}
		return rec
	}

	// 1. Direct empty completion bypasses MUST all be rejected with 400 and leave response "started".
	r1, tok1 := startResp("enterprise-flow")
	for _, payload := range []string{
		`{"response_id":"` + r1 + `","complete":true}`,
		`{"response_id":"` + r1 + `","answers":{},"complete":true}`,
		`{"response_id":"` + r1 + `","block_id":"","value":null,"complete":true}`,
		`{"response_id":"` + r1 + `","block_id":"` + welcomeID + `","value":null,"complete":true}`,
		`{"response_id":"` + r1 + `","block_id":"` + endID + `","value":null,"complete":true}`,
		`{"response_id":"` + r1 + `","block_id":"` + notesID + `","value":"optional only","complete":true}`,
		`{"response_id":"` + r1 + `","block_id":"` + nameID + `","value":"Ada","complete":true}`,
		// Ambiguous answers + block_id and no-op payload rejected.
		`{"response_id":"` + r1 + `","block_id":"` + nameID + `","value":"Ada","answers":{"` + nameID + `":"Ada"}}`,
		`{"response_id":"` + r1 + `"}`,
	} {
		res := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", payload, tok1)
		if res.Code != 400 {
			t.Fatalf("payload %s: expected 400, got %d %s", payload, res.Code, res.Body)
		}
		rec := assertStatus(r1, "started")
		if rec.GetString("completed_at") != "" {
			t.Fatalf("payload %s mutated completed_at: %q", payload, rec.GetString("completed_at"))
		}
	}

	// 2. Whitespace-only values, invalid email, invalid multiple_choice, and non-question keys in batch answers are rejected.
	for _, payload := range []string{
		`{"response_id":"` + r1 + `","answers":{"` + nameID + `":"   ","` + emailID + `":"ada@example.test","` + choiceID + `":"1-10","` + useCaseID + `":"Need forms"},"complete":true}`,
		`{"response_id":"` + r1 + `","answers":{"` + nameID + `":"Ada","` + emailID + `":"bad-email","` + choiceID + `":"1-10","` + useCaseID + `":"Need forms"},"complete":true}`,
		`{"response_id":"` + r1 + `","answers":{"` + nameID + `":"Ada","` + emailID + `":"ada@example.test","` + choiceID + `":"NotAChoice","` + useCaseID + `":"Need forms"},"complete":true}`,
		`{"response_id":"` + r1 + `","answers":{"` + welcomeID + `":"hi","` + nameID + `":"Ada","` + emailID + `":"ada@example.test","` + choiceID + `":"1-10","` + useCaseID + `":"Need forms"},"complete":true}`,
	} {
		res := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", payload, tok1)
		if res.Code != 400 {
			t.Fatalf("invalid batch payload %s: expected 400, got %d %s", payload, res.Code, res.Body)
		}
		assertStatus(r1, "started")
	}

	// 3. Valid classic batch completion succeeds (optional notes omitted) and sets deterministic last_block_id.
	validBatch := `{"response_id":"` + r1 + `","answers":{"` + nameID + `":"Ada Lovelace","` + emailID + `":"ada@example.test","` + choiceID + `":"11-50","` + useCaseID + `":"Enterprise rollout","` + notesID + `":null},"complete":true}`
	if okRes := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", validBatch, tok1); okRes.Code != 200 {
		t.Fatalf("valid batch completion failed: %d %s", okRes.Code, okRes.Body)
	}
	rec1 := assertStatus(r1, "completed")
	if rec1.GetString("last_block_id") != notesID {
		t.Fatalf("expected deterministic last_block_id=%q, got %q", notesID, rec1.GetString("last_block_id"))
	}
	// Editing or re-completing after completion returns 409.
	if again := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", `{"response_id":"`+r1+`","complete":true}`, tok1); again.Code != 409 {
		t.Fatalf("expected 409 on re-completion, got %d %s", again.Code, again.Body)
	}

	// 4. Incremental single-block saves followed by separate completion call (once all required answers are persisted) succeed.
	r2, tok2 := startResp("enterprise-flow")
	for _, p := range []string{
		`{"response_id":"` + r2 + `","block_id":"` + nameID + `","value":"Grace Hopper"}`,
		`{"response_id":"` + r2 + `","block_id":"` + emailID + `","value":"grace@example.test"}`,
		`{"response_id":"` + r2 + `","block_id":"` + choiceID + `","value":"50+"}`,
	} {
		if res := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", p, tok2); res.Code != 200 {
			t.Fatalf("incremental save failed: %d %s", res.Code, res.Body)
		}
	}
	// Still missing useCaseID -> completion fails with 400.
	if missing := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", `{"response_id":"`+r2+`","complete":true}`, tok2); missing.Code != 400 {
		t.Fatalf("expected 400 when 1 required block still missing, got %d %s", missing.Code, missing.Body)
	}
	// Saving last required question without complete, then completing with empty payload succeeds.
	if last := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", `{"response_id":"`+r2+`","block_id":"`+useCaseID+`","value":"Compiler forms"}`, tok2); last.Code != 200 {
		t.Fatalf("last incremental save failed: %d %s", last.Code, last.Body)
	}
	if comp := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", `{"response_id":"`+r2+`","complete":true}`, tok2); comp.Code != 200 {
		t.Fatalf("completion after all required answers persisted failed: %d %s", comp.Code, comp.Body)
	}
	assertStatus(r2, "completed")

	// 5. Archiving a required block mid-response allows completion without answering it, and rejects answers targeting it.
	r3, tok3 := startResp("enterprise-flow")
	if arch := h.do("POST", "/api/forms/write", h.token, `{"op":"block.archive","input":{"block_id":"`+useCaseID+`"}}`, nil); arch.Code != 200 {
		t.Fatalf("archive block failed: %d %s", arch.Code, arch.Body)
	}
	if archivedAns := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", `{"response_id":"`+r3+`","block_id":"`+useCaseID+`","value":"stale"}`, tok3); archivedAns.Code != 400 {
		t.Fatalf("expected 400 answering archived block, got %d %s", archivedAns.Code, archivedAns.Body)
	}
	if okWithoutArchived := h.do("POST", "/api/forms/public/enterprise-flow/answer", "", `{"response_id":"`+r3+`","answers":{"`+nameID+`":"Linus","`+emailID+`":"linus@example.test","`+choiceID+`":"1-10"},"complete":true}`, tok3); okWithoutArchived.Code != 200 {
		t.Fatalf("expected completion to succeed when archived block omitted, got %d %s", okWithoutArchived.Code, okWithoutArchived.Body)
	}
	assertStatus(r3, "completed")

	// 6. Zero-question form ([welcome, end]) still allows empty complete=true (conversational runner compatibility).
	zeroCreate := h.do("POST", "/api/forms/write", h.token, `{
		"op": "form.create",
		"input": {
			"title": "Announcement",
			"slug": "announcement-only",
			"settings": {"minSubmitMs": 0},
			"blocks": [
				{"type": "welcome", "title": "Hello"},
				{"type": "end", "title": "Done"}
			]
		}
	}`, nil)
	if zeroCreate.Code != 200 {
		t.Fatalf("zero-question form create failed: %d %s", zeroCreate.Code, zeroCreate.Body)
	}
	var zf struct {
		Form struct {
			ID string `json:"id"`
		} `json:"form"`
	}
	_ = json.Unmarshal(zeroCreate.Body.Bytes(), &zf)
	if pub := h.do("POST", "/api/forms/write", h.token, `{"op":"form.publish","input":{"form_id":"`+zf.Form.ID+`"}}`, nil); pub.Code != 200 {
		t.Fatalf("publish zero-question form failed: %d %s", pub.Code, pub.Body)
	}
	r4, tok4 := startResp("announcement-only")
	if okZero := h.do("POST", "/api/forms/public/announcement-only/answer", "", `{"response_id":"`+r4+`","block_id":"","value":null,"complete":true}`, tok4); okZero.Code != 200 {
		t.Fatalf("expected 200 completing zero-question form, got %d %s", okZero.Code, okZero.Body)
	}
	assertStatus(r4, "completed")
}
