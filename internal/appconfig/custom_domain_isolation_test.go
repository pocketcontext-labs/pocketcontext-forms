package appconfig

import (
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/formsruntime"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/pocketcontext/server"
)

func TestHostedCustomDomainTwoOriginIsolation(t *testing.T) {
	const (
		primaryDomain = "forms-demo.example.test"
		customDomain  = "forms.customer.example"
		ownerEmail    = "owner@example.test"
	)
	t.Setenv("DROP_DOMAIN", primaryDomain)
	t.Setenv("DROP_CUSTOM_DOMAIN", customDomain)

	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)

	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	owner := core.NewRecord(users)
	owner.SetEmail(ownerEmail)
	owner.SetPassword("a very strong synthetic password")
	owner.SetVerified(true)
	if err := app.Save(owner); err != nil {
		t.Fatal(err)
	}
	token, err := owner.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}

	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	projectDir := t.TempDir()
	cacheDir := t.TempDir()
	p := &appserver.Project{Dir: projectDir, DB: filepath.Join(projectDir, "forms.db"), Cache: cacheDir}
	server.RegisterDatabase(app, filepath.Join(root, "server.json"), filepath.Join(app.DataDir(), "data.db"))
	bindPublicGuards(app)
	if err := formsruntime.Register(app, appserver.RegisterContext{Project: p, LivePath: filepath.Join(app.DataDir(), "data.db")}); err != nil {
		t.Fatal(err)
	}

	readerDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(readerDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(readerDir, "index.html"), []byte("<!doctype html><title>Forms Studio</title><body>STUDIO_UI</body>"), 0o644); err != nil {
		t.Fatal(err)
	}

	hostedCfg := &appserver.HostedConfig{
		OwnerEmail:        ownerEmail,
		SendSignInCode:    func(string) error { return nil },
		IdentityLoginPath: "/api/drop/sign-in",
		IdentityLogin: &appserver.HostedIdentityLogin{
			Binding: appserver.HostedIdentityBinding{
				Issuer: "https://issuer.example", Audience: "forms-guest", Subject: "owner-1",
				Keys: map[string]*rsa.PublicKey{"active": {}},
			},
			AuthorizationURL: "https://issuer.example/oidc/authorize",
			TokenURL:         "https://issuer.example/oidc/token",
			RedirectURL:      "https://" + primaryDomain + "/",
		},
	}

	ts, err := Runtime.NewTestServer(app, appserver.TestServerOptions{
		Domain:            primaryDomain,
		PublicOnlyDomains: []string{customDomain},
		Cache:             cacheDir,
		Hosted:            true,
		MCP:               true,
		HostedConfig:      hostedCfg,
		ReaderDir:         readerDir,
		MCPHandler:        http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}) })

	// Create and publish a form via the authenticated primary origin API.
	createBody := `{
		"op": "form.create",
		"input": {
			"title": "Contact Us",
			"slug": "contact",
			"blocks": [{"type": "short_text", "title": "Your name", "required": true}]
		}
	}`
	createReq := httptest.NewRequest(http.MethodPost, "https://"+primaryDomain+"/api/forms/write", strings.NewReader(createBody))
	createReq.Host = primaryDomain
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Authorization", token)
	createW := httptest.NewRecorder()
	ts.Public().ServeHTTP(createW, createReq)
	if createW.Code != http.StatusOK {
		t.Fatalf("form.create failed: %d %s", createW.Code, createW.Body.String())
	}
	var created struct {
		Form struct {
			ID string `json:"id"`
		} `json:"form"`
	}
	if err := json.Unmarshal(createW.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	pubBody := `{"op":"form.publish","input":{"form_id":"` + created.Form.ID + `"}}`
	pubReq := httptest.NewRequest(http.MethodPost, "https://"+primaryDomain+"/api/forms/write", strings.NewReader(pubBody))
	pubReq.Host = primaryDomain
	pubReq.Header.Set("Content-Type", "application/json")
	pubReq.Header.Set("Authorization", token)
	pubW := httptest.NewRecorder()
	ts.Public().ServeHTTP(pubW, pubReq)
	if pubW.Code != http.StatusOK {
		t.Fatalf("form.publish failed: %d %s", pubW.Code, pubW.Body.String())
	}

	// 1. Custom domain serves public form pages and public form JSON, never Studio UI.
	formW := httptest.NewRecorder()
	formReq := httptest.NewRequest(http.MethodGet, "https://"+customDomain+"/f/contact", nil)
	formReq.Host = customDomain
	ts.Public().ServeHTTP(formW, formReq)
	if formW.Code != http.StatusOK || strings.Contains(formW.Body.String(), "STUDIO_UI") {
		t.Fatalf("custom domain /f/contact: code=%d body=%q", formW.Code, formW.Body.String())
	}

	jsonW := httptest.NewRecorder()
	jsonReq := httptest.NewRequest(http.MethodGet, "https://"+customDomain+"/api/forms/public/contact", nil)
	jsonReq.Host = customDomain
	ts.Public().ServeHTTP(jsonW, jsonReq)
	if jsonW.Code != http.StatusOK || !strings.Contains(jsonW.Body.String(), `"slug":"contact"`) {
		t.Fatalf("custom domain /api/forms/public/contact: code=%d body=%q", jsonW.Code, jsonW.Body.String())
	}

	// 2. Custom domain returns neutral 404 with zero PocketContext brand strings for Studio root, MCP, OAuth, bundle, and admin routes.
	blocked := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/", ""},
		{http.MethodGet, "/mcp", ""},
		{http.MethodPost, "/mcp", "{}"},
		{http.MethodDelete, "/mcp", ""},
		{http.MethodGet, "/.well-known/oauth-protected-resource", ""},
		{http.MethodGet, "/.well-known/oauth-protected-resource/mcp", ""},
		{http.MethodGet, "/.well-known/oauth-authorization-server", ""},
		{http.MethodGet, "/.well-known/drop/wake", ""},
		{http.MethodGet, "/oauth/authorize", ""},
		{http.MethodPost, "/oauth/register", `{"redirect_uris":["https://client.example/cb"]}`},
		{http.MethodPost, "/oauth/token", ""},
		{http.MethodGet, "/oauth/connections", ""},
		{http.MethodGet, "/oauth/app.js", ""},
		{http.MethodGet, "/bundle", ""},
		{http.MethodGet, "/bundle/", ""},
		{http.MethodGet, "/bundle/login", ""},
		{http.MethodGet, "/bundle/login.js", ""},
		{http.MethodGet, "/api/", ""},
		{http.MethodGet, "/api/bundle/auth-mode", ""},
		{http.MethodGet, "/api/bundle/instance", ""},
		{http.MethodGet, "/api/context/maintenance", ""},
		{http.MethodPost, "/api/forms/read", `{"op":"forms.list"}`},
		{http.MethodGet, "/api/drop/sign-in", ""},
		{http.MethodPost, "/api/drop/sign-in", `{"code":"a","state":"b"}`},
		{http.MethodPost, "/api/collections/users/request-otp", `{"email":"owner@example.test"}`},
		{http.MethodPost, "/api/collections/users/auth-with-otp-code", `{"otpId":"a","code":"123456"}`},
		{http.MethodGet, "/_/", ""},
		{http.MethodGet, "/_", ""},
	}
	for _, tc := range blocked {
		req := httptest.NewRequest(tc.method, "https://"+customDomain+tc.path, strings.NewReader(tc.body))
		req.Host = customDomain
		if tc.body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		ts.Public().ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("custom domain %s %s: status=%d, want 404 (body=%q)", tc.method, tc.path, w.Code, w.Body.String())
		}
		if strings.Contains(strings.ToLower(w.Body.String()), "pocketcontext") {
			t.Fatalf("custom domain %s %s leaked brand in body: %q", tc.method, tc.path, w.Body.String())
		}
		if w.Header().Get("WWW-Authenticate") != "" {
			t.Fatalf("custom domain %s %s leaked WWW-Authenticate: %q", tc.method, tc.path, w.Header().Get("WWW-Authenticate"))
		}
		for k, vals := range w.Header() {
			if strings.Contains(strings.ToLower(k), "pocketcontext") {
				t.Fatalf("custom domain %s %s leaked brand in header key %q", tc.method, tc.path, k)
			}
			for _, v := range vals {
				if strings.Contains(strings.ToLower(v), "pocketcontext") {
					t.Fatalf("custom domain %s %s leaked brand in header %s=%q", tc.method, tc.path, k, v)
				}
			}
		}
	}

	// 3. Primary Drop domain keeps Studio UI, OAuth discovery, MCP, and federated sign-in working normally.
	studioW := httptest.NewRecorder()
	studioReq := httptest.NewRequest(http.MethodGet, "https://"+primaryDomain+"/", nil)
	studioReq.Host = primaryDomain
	ts.Public().ServeHTTP(studioW, studioReq)
	if studioW.Code != http.StatusOK || !strings.Contains(studioW.Body.String(), "STUDIO_UI") {
		t.Fatalf("primary /: code=%d body=%q", studioW.Code, studioW.Body.String())
	}

	prW := httptest.NewRecorder()
	prReq := httptest.NewRequest(http.MethodGet, "https://"+primaryDomain+"/.well-known/oauth-protected-resource/mcp", nil)
	prReq.Host = primaryDomain
	ts.Public().ServeHTTP(prW, prReq)
	if prW.Code != http.StatusOK {
		t.Fatalf("primary protected-resource = %d %s", prW.Code, prW.Body.String())
	}
	var pr map[string]any
	if err := json.Unmarshal(prW.Body.Bytes(), &pr); err != nil {
		t.Fatal(err)
	}
	if pr["resource"] != "https://"+primaryDomain+"/mcp" || pr["resource_name"] != "PocketContext Forms" {
		t.Fatalf("unexpected primary protected-resource: %+v", pr)
	}

	asW := httptest.NewRecorder()
	asReq := httptest.NewRequest(http.MethodGet, "https://"+primaryDomain+"/.well-known/oauth-authorization-server", nil)
	asReq.Host = primaryDomain
	ts.Public().ServeHTTP(asW, asReq)
	if asW.Code != http.StatusOK || !strings.Contains(asW.Body.String(), `"issuer":"https://`+primaryDomain+`"`) {
		t.Fatalf("primary auth-server = %d %s", asW.Code, asW.Body.String())
	}

	authzW := httptest.NewRecorder()
	authzReq := httptest.NewRequest(http.MethodGet, "https://"+primaryDomain+"/oauth/authorize", nil)
	authzReq.Host = primaryDomain
	ts.Public().ServeHTTP(authzW, authzReq)
	if authzW.Code != http.StatusBadRequest {
		t.Fatalf("primary /oauth/authorize = %d, want 400", authzW.Code)
	}

	mcpW := httptest.NewRecorder()
	mcpReq := httptest.NewRequest(http.MethodPost, "https://"+primaryDomain+"/mcp", strings.NewReader("{}"))
	mcpReq.Host = primaryDomain
	ts.Public().ServeHTTP(mcpW, mcpReq)
	if mcpW.Code != http.StatusUnauthorized || !strings.Contains(mcpW.Header().Get("WWW-Authenticate"), "https://"+primaryDomain+"/.well-known/oauth-protected-resource/mcp") {
		t.Fatalf("primary /mcp = %d hdr=%q", mcpW.Code, mcpW.Header().Get("WWW-Authenticate"))
	}

	idW := httptest.NewRecorder()
	idReq := httptest.NewRequest(http.MethodGet, "https://"+primaryDomain+"/api/drop/sign-in", nil)
	idReq.Host = primaryDomain
	ts.Public().ServeHTTP(idW, idReq)
	if idW.Code != http.StatusSeeOther {
		t.Fatalf("primary /api/drop/sign-in = %d, want 303", idW.Code)
	}
}
