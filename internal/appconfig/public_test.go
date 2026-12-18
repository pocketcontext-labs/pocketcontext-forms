package appconfig

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
	"github.com/pocketcontext-labs/pocketcontext-core/appserver/routepolicytest"

	"github.com/pocketcontext-labs/pocketcontext-forms/internal/formsruntime"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/pocketcontext/server"
)

const (
	publicDomain = "forms.example.test"
	listed       = "forms"
)

// publicAllow is the golden table of what the public origin allows.
func publicAllow() []routepolicytest.Case {
	var cases []routepolicytest.Case
	add := func(allow bool, method string, paths ...string) {
		for _, path := range paths {
			cases = append(cases, routepolicytest.Case{Method: method, Path: path, Allow: allow})
		}
	}
	readAllowed := []string{
		"/", "/bundle/login", "/bundle/login.js", "/api/bundle/auth-mode",
		"/assets/index-5P1JB3IQ.js", "/assets/ibm-plex-sans-400-latin-BD64o3ke.woff2",
		"/api/context/schema", "/api/realtime",
		"/api/forms/portable-backup",
		"/api/forms/asset/abc123def456789", "/api/forms/export/abc123def456789.csv",
		"/f/meetup-signup", "/f/meetup-signup/theme.css", "/f/meetup-signup/assets/abc123def456789",
		"/api/forms/public/meetup-signup",
		"/api/forms/public/meetup-signup/challenge",
	}
	add(true, "GET", append(readAllowed, "/api/drop/sign-in")...)
	add(true, "HEAD", readAllowed...)
	add(true, "POST",
		"/api/bundle/redeem",
		"/api/collections/users/auth-with-password",
		"/api/collections/users/auth-refresh",
		"/api/drop/sign-in",
		"/api/context/query",
		"/api/context/search",
		"/api/realtime",
		"/api/forms/read",
		"/api/forms/write",
		"/api/forms/agent-write",
		"/api/forms/asset",
		"/api/forms/public/meetup-signup/start",
		"/api/forms/public/meetup-signup/answer",
	)
	// Near misses and generic PocketBase collection REST routes stay denied.
	add(false, "GET",
		"/index.html", "/favicon.ico", "/assets/", "/assets/.hidden.js", "/assets/name.map", "/assets/x/y.js",
		"/api/bundle/version", "/api/health", "/api/context/query",
		"/api/collections/forms/records", "/api/collections/forms/records/abc123def456789",
		"/api/collections/users/records", "/api/collections/_superusers/records",
		"/oauth/authorize", "/mcp",
		"/f/", "/f/UPPERCASE", "/f/bad_slug", "/f/a/b", "/f/slug/assets/",
		"/f/UPPERCASE/theme.css", "/f/bad_slug/theme.css", "/f/demo/other.css", "/f/demo/theme.css/extra", "/f/../theme.css",
	)
	add(false, "POST",
		"/", "/api/context/schema", "/api/bundle/auth-mode", "/api/bundle/reader-code",
		"/api/collections/forms/records", "/api/collections/users/records",
		"/api/collections/_superusers/auth-with-password",
		"/oauth/token", "/oauth/register", "/mcp",
		"/f/meetup-signup", "/f/meetup-signup/theme.css", "/api/forms/public/meetup-signup/challenge", "/api/forms/public/meetup-signup/delete",
	)
	add(false, "PUT", "/api/forms/write", "/api/context/query", "/api/collections/forms/records/abc123def456789", "/f/meetup-signup/theme.css")
	add(false, "DELETE", "/api/collections/forms/records/abc123def456789", "/api/collections/users/records/abc123def456789", "/f/meetup-signup/theme.css")
	add(false, "PATCH", "/api/collections/forms/records/abc123def456789", "/api/collections/users/records/abc123def456789")
	return cases
}

func TestPublicRouteTable(t *testing.T) {
	route := PublicRoute(nil)
	routepolicytest.Check(t, route, publicAllow())
	routepolicytest.Check(t, route, routepolicytest.CommonDenied())
}

func TestPublicRouteFailsClosed(t *testing.T) {
	bad := []struct{ name, config string }{
		{"not json", `{`},
		{"no public section", `{"authCollection":"users","tables":{"a":["id"]}}`},
		{"empty list", `{"authCollection":"users","tables":{"a":["id"]},"public":{"collections":[]}}`},
		{"no auth collection", `{"tables":{"a":["id"]},"public":{"collections":["a"]}}`},
		{"auth collection", `{"authCollection":"users","tables":{"users":["id"]},"public":{"collections":["users"]}}`},
		{"auth collection case", `{"authCollection":"users","tables":{"Users":["id"]},"public":{"collections":["Users"]}}`},
		{"system collection", `{"authCollection":"users","tables":{"_superusers":["id"]},"public":{"collections":["_superusers"]}}`},
		{"not in tables", `{"authCollection":"users","tables":{"a":["id"]},"public":{"collections":["a","b"]}}`},
		{"odd name", `{"authCollection":"users","tables":{"a/b":["id"]},"public":{"collections":["a/b"]}}`},
		{"duplicate", `{"authCollection":"users","tables":{"a":["id"]},"public":{"collections":["a","a"]}}`},
		{"table not listed", `{"authCollection":"users","tables":{"a":["id"],"b":["id"]},"public":{"collections":["a"]}}`},
	}
	for _, c := range bad {
		cfg, err := ParsePublicConfig([]byte(c.config))
		if err == nil {
			t.Errorf("%s: accepted", c.name)
		}
		for _, path := range []string{"/", "/api/context/query", "/api/forms/read"} {
			if publicRoute(cfg, err)("GET", path) || publicRoute(cfg, err)("POST", path) {
				t.Errorf("%s: %s allowed", c.name, path)
			}
		}
	}
	unreadable := publicRoute(nil, errors.New("missing server.json"))
	for _, c := range publicAllow() {
		if unreadable(c.Method, c.Path) {
			t.Errorf("missing config allows %s %s", c.Method, c.Path)
		}
	}
}

func TestPublicPasswordRule(t *testing.T) {
	for password, want := range map[string]bool{
		"":                        false,
		"short":                   false,
		"elevenchars":             false,
		"aaaaaaaaaaaaaaaa":        false,
		"abababababababab":        false,
		"synthetic test password": true,
		"twelve chars":            true,
		"pässwörd-läng":           true,
	} {
		if got := publicPasswordStrong(password); got != want {
			t.Errorf("%q: %v, want %v", password, got, want)
		}
	}
}

func publicAccount(t *testing.T, app core.App, password string) *core.Record {
	t.Helper()
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(users)
	record.SetEmail(Identity.LocalAccountEmail)
	record.SetPassword(password)
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestPublicModeRefusesWeakAccounts(t *testing.T) {
	app := newHookApp(t)
	bindPublicGuards(app)
	cfg, err := LoadPublicConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPublicReady(app, cfg); err == nil || !strings.Contains(err.Error(), "init") {
		t.Fatalf("no account: %v", err)
	}
	record := publicAccount(t, app, "synthetic")
	if err := checkPublicReady(app, cfg); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("weak password: %v", err)
	}
	record.SetPassword("a stronger synthetic password")
	if err := app.Save(record); err != nil {
		t.Fatal(err)
	}
	if err := checkPublicReady(app, cfg); err != nil {
		t.Fatalf("strong password: %v", err)
	}
	reloaded, err := app.FindRecordById("users", record.Id)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Save(reloaded); err != nil {
		t.Fatal(err)
	}
	if err := checkPublicReady(app, cfg); err != nil {
		t.Fatalf("unrelated save: %v", err)
	}
	reloaded.SetPassword("weakagain")
	if err := app.Save(reloaded); err != nil {
		t.Fatal(err)
	}
	if err := checkPublicReady(app, cfg); err == nil {
		t.Fatal("weak password after a strong one was accepted")
	}
}

type publicFixture struct {
	t      *testing.T
	app    core.App
	server *appserver.TestServer
	token  string
}

func newPublicFixture(t *testing.T) *publicFixture {
	t.Helper()
	app := newHookApp(t)
	bindPublicGuards(app)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	projectDir := t.TempDir()
	cacheDir := t.TempDir()
	p := &appserver.Project{Dir: projectDir, DB: filepath.Join(projectDir, "forms.db"), Cache: cacheDir}
	server.RegisterDatabase(app, filepath.Join(root, "server.json"), filepath.Join(app.DataDir(), "data.db"))
	if err := formsruntime.Register(app, appserver.RegisterContext{Project: p, LivePath: filepath.Join(app.DataDir(), "data.db")}); err != nil {
		t.Fatal(err)
	}
	readerDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(readerDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(readerDir, "index.html"), []byte("<html>synthetic</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	test, err := Runtime.NewTestServer(app, appserver.TestServerOptions{Domain: publicDomain, Cache: cacheDir, ReaderDir: readerDir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}) })
	account := publicAccount(t, app, "a stronger synthetic password")
	token, err := account.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return &publicFixture{t, app, test, token}
}

func (f *publicFixture) request(method, path, token, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	request := httptest.NewRequest(method, "https://"+publicDomain+path, strings.NewReader(body))
	request.Host = publicDomain
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", token)
	}
	response := httptest.NewRecorder()
	f.server.Public().ServeHTTP(response, request)
	return response
}

func TestPublicHandlerAnonymousAndAuthenticated(t *testing.T) {
	f := newPublicFixture(t)
	if status := f.request("GET", "/", "", "").Code; status != 200 {
		t.Errorf("public GET / = %d, want 200", status)
	}
	if status := f.request("GET", "/api/bundle/auth-mode", "", "").Code; status != 200 {
		t.Errorf("auth-mode = %d, want 200", status)
	}
	// Authenticated endpoints reject anonymous callers.
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/context/schema", ""},
		{"POST", "/api/context/query", `{"sql":"SELECT 1"}`},
		{"POST", "/api/forms/read", `{"op":"dashboard"}`},
		{"POST", "/api/forms/write", `{"op":"form.create","input":{"title":"Anon"}}`},
		{"POST", "/api/forms/agent-write", `{"op":"form.create","input":{"title":"Anon"}}`},
		{"GET", "/api/forms/portable-backup", ""},
	} {
		status := f.request(c.method, c.path, "", c.body).Code
		if status < 400 || status >= 500 {
			t.Errorf("anonymous %s %s = %d", c.method, c.path, status)
		}
	}
	// Generic collection REST routes are blocked on public listener even when authenticated.
	if status := f.request("GET", "/api/collections/forms/records", f.token, "").Code; status != 404 {
		t.Errorf("generic collection REST = %d, want 404", status)
	}
	// Signed-in owner can create and publish a form.
	created := f.request("POST", "/api/forms/write", f.token, `{"op":"form.create","input":{"title":"Contact","slug":"contact-us"}}`)
	if created.Code != 200 {
		t.Fatalf("create = %d %s", created.Code, created.Body)
	}
	var res struct {
		Form struct {
			ID string `json:"id"`
		} `json:"form"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	// Draft form is 404 anonymously.
	if status := f.request("GET", "/api/forms/public/contact-us", "", "").Code; status != 404 {
		t.Errorf("draft public form = %d, want 404", status)
	}
	// Publish form -> 200 anonymously.
	if pub := f.request("POST", "/api/forms/agent-write", f.token, `{"op":"form.publish","input":{"form_id":"`+res.Form.ID+`"}}`); pub.Code != 200 {
		t.Fatalf("publish = %d %s", pub.Code, pub.Body)
	}
	if status := f.request("GET", "/api/forms/public/contact-us", "", "").Code; status != 200 {
		t.Errorf("published public form = %d, want 200", status)
	}
}

func TestPublicRealtimeAllowlist(t *testing.T) {
	f := newPublicFixture(t)
	client := subscriptions.NewDefaultClient()
	f.app.SubscriptionsBroker().Register(client)
	subscribe := func(topic string) int {
		body, _ := json.Marshal(map[string]any{"clientId": client.Id(), "subscriptions": []string{topic}})
		return f.request("POST", "/api/realtime", f.token, string(body)).Code
	}
	if status := subscribe(listed + "/*"); status != http.StatusNoContent {
		t.Errorf("listed subscription = %d", status)
	}
	for _, topic := range []string{"users/*", "form_idempotency/*", "_superusers/*?options=%7B%7D"} {
		if status := subscribe(topic); status != http.StatusForbidden {
			t.Errorf("subscription %s = %d, want 403", topic, status)
		}
	}
}

func TestPublicServingRefusesWeakPassword(t *testing.T) {
	publicServing.Store(true)
	t.Cleanup(func() { publicServing.Store(false) })
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	bindPublicGuards(app)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	weak := core.NewRecord(users)
	weak.SetEmail("weak@example.invalid")
	weak.SetPassword("aaaaaaaa")
	if err := app.Save(weak); err == nil {
		t.Fatal("a weak password was accepted while serving publicly")
	}
	strong := core.NewRecord(users)
	strong.SetEmail("strong@example.invalid")
	strong.SetPassword("correct horse battery staple")
	if err := app.Save(strong); err != nil {
		t.Fatalf("a strong password was refused: %v", err)
	}
}
