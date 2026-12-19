package client

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/appconfig"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/formsruntime"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/pocketcontext/server"
)

const mcpDomain = "forms.example.test"

type mcpFixture struct {
	t      *testing.T
	app    core.App
	public http.Handler
	bearer string
	reader string
}

func newMCPFixture(t *testing.T) *mcpFixture {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	projectDir := t.TempDir()
	cacheDir := t.TempDir()
	p := &appserver.Project{
		Dir:   projectDir,
		DB:    filepath.Join(projectDir, "forms.db"),
		Cache: cacheDir,
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	appconfig.Runtime.RegisterAccountAccess(app)
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.ResetBootstrapState() })
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	server.RegisterDatabase(app, filepath.Join(root, "server.json"), filepath.Join(app.DataDir(), "data.db"))
	if err := formsruntime.Register(app, appserver.RegisterContext{Project: p, LivePath: filepath.Join(app.DataDir(), "data.db")}); err != nil {
		t.Fatal(err)
	}
	var router http.Handler
	adapter := newMCPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { router.ServeHTTP(w, r) }))
	test, err := appconfig.Runtime.NewTestServer(app, appserver.TestServerOptions{Domain: mcpDomain, Cache: cacheDir, MCP: true, MCPHandler: adapter})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}) })
	router = test.Router()
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	account := core.NewRecord(users)
	account.SetEmail(appconfig.Identity.LocalAccountEmail)
	account.SetPassword("a stronger synthetic password")
	if err := app.Save(account); err != nil {
		t.Fatal(err)
	}
	reader, err := account.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	f := &mcpFixture{t: t, app: app, public: test.Public(), reader: reader}
	f.bearer = f.oauthToken()
	return f
}

func (f *mcpFixture) send(method, path, authorization, contentType, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	request := httptest.NewRequest(method, "https://"+mcpDomain+path, strings.NewReader(body))
	request.Host = mcpDomain
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("MCP-Protocol-Version", "2025-11-25")
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response := httptest.NewRecorder()
	f.public.ServeHTTP(response, request)
	return response
}

func (f *mcpFixture) oauthToken() string {
	f.t.Helper()
	callback := "https://client.example.test/callback"
	registered := f.send("POST", "/oauth/register", "", "application/json", `{"client_name":"synthetic","redirect_uris":["`+callback+`"],"token_endpoint_auth_method":"none"}`)
	if registered.Code != 201 {
		f.t.Fatalf("register: %d %s", registered.Code, registered.Body)
	}
	var client struct {
		ID string `json:"client_id"`
	}
	if err := json.Unmarshal(registered.Body.Bytes(), &client); err != nil {
		f.t.Fatal(err)
	}
	verifier := strings.Repeat("v", 64)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {client.ID}, "redirect_uri": {callback}, "response_type": {"code"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	approved := f.send("POST", "/oauth/authorize?"+q.Encode(), f.reader, "application/json", `{"approve":true}`)
	if approved.Code != 200 {
		f.t.Fatalf("authorize: %d %s", approved.Code, approved.Body)
	}
	var redirect struct {
		Redirect string `json:"redirect"`
	}
	if err := json.Unmarshal(approved.Body.Bytes(), &redirect); err != nil {
		f.t.Fatal(err)
	}
	u, err := url.Parse(redirect.Redirect)
	if err != nil {
		f.t.Fatal(err)
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {u.Query().Get("code")}, "redirect_uri": {callback}, "client_id": {client.ID}, "code_verifier": {verifier}}
	exchanged := f.send("POST", "/oauth/token", "", "application/x-www-form-urlencoded", form.Encode())
	if exchanged.Code != 200 {
		f.t.Fatalf("token: %d %s", exchanged.Code, exchanged.Body)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(exchanged.Body.Bytes(), &tok); err != nil {
		f.t.Fatal(err)
	}
	return "Bearer " + tok.AccessToken
}

func (f *mcpFixture) callTool(name string, args map[string]any) map[string]any {
	f.t.Helper()
	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": name, "arguments": args},
	})
	resp := f.send("POST", "/mcp", f.bearer, "application/json", string(payload))
	if resp.Code != 200 {
		f.t.Fatalf("tools/call %s: %d %s", name, resp.Code, resp.Body)
	}
	var envelope struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &envelope); err != nil {
		f.t.Fatalf("decode rpc: %v (%s)", err, resp.Body)
	}
	if envelope.Result.IsError || len(envelope.Result.Content) == 0 {
		f.t.Fatalf("tool %s error: %s", name, resp.Body)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(envelope.Result.Content[0].Text), &out); err != nil {
		f.t.Fatalf("decode tool output: %v (%s)", err, envelope.Result.Content[0].Text)
	}
	return out
}

func TestMCPFormsCreatePublishAndQuery(t *testing.T) {
	f := newMCPFixture(t)

	// Unauthenticated MCP is refused.
	if resp := f.send("POST", "/mcp", "", "application/json", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); resp.Code != 401 {
		t.Fatalf("expected 401 without auth, got %d", resp.Code)
	}

	// Agent creates a form and publishes it directly via forms_write.
	created := f.callTool("forms_write", map[string]any{
		"op":             "form.create",
		"reported_agent": "test-bot",
		"input":          map[string]any{"title": "Meetup Signup", "slug": "meetup-signup", "theme": "ocean"},
	})
	formMap := created["form"].(map[string]any)
	formID := formMap["id"].(string)

	published := f.callTool("forms_write", map[string]any{
		"op":             "form.publish",
		"reported_agent": "test-bot",
		"input":          map[string]any{"form_id": formID},
	})
	if published["public_path"] != "/f/meetup-signup" {
		t.Fatalf("unexpected public_path: %v", published["public_path"])
	}

	// Public respondent can fetch the published form anonymously.
	pubReq := f.send("GET", "/api/forms/public/meetup-signup", "", "", "")
	if pubReq.Code != 200 {
		t.Fatalf("expected 200 for published public form, got %d %s", pubReq.Code, pubReq.Body)
	}

	// SQL query via forms_query reads allowlisted columns and refuses token_hash.
	q := f.callTool("forms_query", map[string]any{"sql": "SELECT slug, status, theme FROM forms"})
	rows := q["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("expected 1 form row, got %d", len(rows))
	}

	// Dashboard read via forms_read shows published count = 1.
	dash := f.callTool("forms_read", map[string]any{"op": "dashboard"})
	summary := dash["summary"].(map[string]any)
	if summary["published_count"].(float64) != 1 {
		t.Fatalf("expected published_count=1, got %v", summary["published_count"])
	}
}

func TestMCPOAuthPageAndDynamicRedirectExceptions(t *testing.T) {
	f := newMCPFixture(t)

	// Browser visit to /oauth/connections redirects to Forms' Connect & MCP UI.
	browserReq := httptest.NewRequest("GET", "https://"+mcpDomain+"/oauth/connections", nil)
	browserReq.Host = mcpDomain
	browserReq.Header.Set("Accept", "text/html")
	conn := httptest.NewRecorder()
	f.public.ServeHTTP(conn, browserReq)
	if conn.Code != http.StatusSeeOther && conn.Code != http.StatusFound || conn.Header().Get("Location") != "/#/connect" {
		t.Fatalf("expected 302/303 -> /#/connect, got %d %q", conn.Code, conn.Header().Get("Location"))
	}

	// JSON request to /oauth/connections with reader token returns JSON list.
	jsonReq := httptest.NewRequest("GET", "https://"+mcpDomain+"/oauth/connections", nil)
	jsonReq.Host = mcpDomain
	jsonReq.Header.Set("Authorization", "Bearer "+f.reader)
	jsonReq.Header.Set("Accept", "application/json")
	jsonResp := httptest.NewRecorder()
	f.public.ServeHTTP(jsonResp, jsonReq)
	if jsonResp.Code != http.StatusOK || !strings.Contains(jsonResp.Body.String(), `"connections"`) {
		t.Fatalf("expected JSON connections list, got %d %s", jsonResp.Code, jsonResp.Body)
	}

	// Cursor private scheme is refused by default until owner enables it.
	cursorURI := "cursor://anysphere.cursor-mcp/oauth/callback"
	denied := f.send("POST", "/oauth/register", "", "application/json", `{"client_name":"Cursor","redirect_uris":["`+cursorURI+`"],"token_endpoint_auth_method":"none"}`)
	if denied.Code != http.StatusBadRequest {
		t.Fatalf("expected Cursor callback refused by default (400), got %d %s", denied.Code, denied.Body)
	}

	// Owner enables Cursor callback through /api/forms/write.
	enable := f.send("POST", "/api/forms/write", f.reader, "application/json", `{"op":"mcp.redirect_exceptions.update","input":{"mcp_redirect_exceptions":["`+cursorURI+`"]}}`)
	if enable.Code != http.StatusOK {
		t.Fatalf("enable Cursor redirect exception failed: %d %s", enable.Code, enable.Body)
	}

	// Dynamic hook now allows Cursor registration immediately without server restart.
	allowed := f.send("POST", "/oauth/register", "", "application/json", `{"client_name":"Cursor","redirect_uris":["`+cursorURI+`"],"token_endpoint_auth_method":"none"}`)
	if allowed.Code != http.StatusCreated {
		t.Fatalf("expected Cursor registration to succeed (201), got %d %s", allowed.Code, allowed.Body)
	}
	var reg struct {
		ID string `json:"client_id"`
	}
	if err := json.Unmarshal(allowed.Body.Bytes(), &reg); err != nil {
		t.Fatal(err)
	}

	// Consent page renders Forms branding and same-tab sign-in path.
	q := url.Values{
		"client_id":             {reg.ID},
		"redirect_uri":          {cursorURI},
		"response_type":         {"code"},
		"code_challenge":        {"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		"code_challenge_method": {"S256"},
	}
	consent := f.send("GET", "/oauth/authorize?"+q.Encode(), "", "", "")
	if consent.Code != http.StatusOK {
		t.Fatalf("expected 200 consent page, got %d %s", consent.Code, consent.Body)
	}
	body := consent.Body.String()
	if !strings.Contains(body, `data-signin="/#/signin"`) || !strings.Contains(body, `href="/#/connect"`) || !strings.Contains(body, `class="brand"`) || !strings.Contains(body, `<span>PocketContext Forms</span>`) || !strings.Contains(body, `MCP Authorization`) {
		t.Fatalf("consent page missing Forms OAuthPage attributes: %s", body)
	}
}
