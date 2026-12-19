package appconfig

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pocketcontext-labs/pocketcontext-forms/internal/pocketcontext/server"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/pocketcontext/sqlread"
)

var sqliteTagOptions = map[string]string{
	"sqlite_math_functions": "ENABLE_MATH_FUNCTIONS",
	"sqlite_percentile":     "ENABLE_PERCENTILE",
	"sqlite_fts5":           "ENABLE_FTS5",
}

var forbiddenSQLiteTags = []string{"sqlite_icu", "icu", "sqlite_userauth", "sqlite_allow_uri_authority", "sqlite_secure_delete",
	"sqlite_secure_delete_fast", "sqlite_vacuum_full", "sqlite_vacuum_incr", "sqlite_foreign_keys", "sqlite_app_armor", "sqlite_os_trace"}

func buildTags(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "build-tags.txt"))
	if err != nil {
		t.Fatal(err)
	}
	tags := map[string]bool{}
	for _, tag := range strings.Split(strings.TrimSpace(string(data)), ",") {
		tags[tag] = true
	}
	return tags
}

func TestSQLiteCompileOptions(t *testing.T) {
	tags := buildTags(t)
	for tag := range sqliteTagOptions {
		if !tags[tag] {
			t.Errorf("build-tags.txt lacks %s", tag)
		}
	}
	for tag := range tags {
		if strings.HasPrefix(tag, "sqlite_") {
			if _, known := sqliteTagOptions[tag]; !known {
				t.Errorf("build-tags.txt enables %s, which this test does not check", tag)
			}
		}
	}
	for _, tag := range forbiddenSQLiteTags {
		if tags[tag] {
			t.Errorf("build-tags.txt must not enable %s", tag)
		}
	}

	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query("SELECT compile_options FROM pragma_compile_options")
	if err != nil {
		t.Fatal(err)
	}
	options := map[string]bool{}
	for rows.Next() {
		var option string
		if err := rows.Scan(&option); err != nil {
			t.Fatal(err)
		}
		option, _, _ = strings.Cut(option, "=")
		options[option] = true
	}
	rows.Close()
	for tag, option := range sqliteTagOptions {
		if option != "" && !options[option] {
			t.Errorf("%s: compile option %s missing", tag, option)
		}
	}
	for _, option := range []string{"USER_AUTHENTICATION", "SECURE_DELETE", "ENABLE_ICU", "DEFAULT_FOREIGN_KEYS", "ENABLE_API_ARMOR"} {
		if options[option] {
			t.Errorf("unexpected compile option %s", option)
		}
	}
	for _, statement := range []string{
		"SELECT round(sqrt(16) + pi(), 2)",
		"SELECT median(value) FROM json_each('[1,2,9]')",
		"CREATE VIRTUAL TABLE probe_fts USING fts5(body)",
		"CREATE TABLE probe(id INTEGER PRIMARY KEY, v)",
		"INSERT INTO probe(v) VALUES (1), (2)",
		"SELECT count(*) FROM pragma_function_list",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Errorf("%s: %v", statement, err)
		}
	}
}

func TestSQLReaderDeniesSQLiteInternalsAndSecrets(t *testing.T) {
	cfg, err := server.LoadConfig(filepath.Join("..", "..", "server.json"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "data.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA journal_mode=WAL;
		CREATE TABLE users(id TEXT PRIMARY KEY, email TEXT, password TEXT, tokenKey TEXT);
		CREATE TABLE forms(id TEXT PRIMARY KEY, title TEXT, slug TEXT, status TEXT, theme TEXT, logo_asset_id TEXT, settings_json TEXT, revision INTEGER, published_at TEXT, archived_at TEXT, notify_webhook_url TEXT, notify_webhook_secret TEXT, notify_webhook_format TEXT, webhook_last_status INTEGER, webhook_last_error TEXT, webhook_last_delivery_at TEXT, created TEXT, updated TEXT);
		CREATE TABLE form_blocks(id TEXT PRIMARY KEY, form_id TEXT, position INTEGER, type TEXT, title TEXT, description TEXT, required INTEGER, image_asset_id TEXT, options_json TEXT, archived_at TEXT, created TEXT, updated TEXT);
		CREATE TABLE form_responses(id TEXT PRIMARY KEY, form_id TEXT, token_hash TEXT, status TEXT, spam_reason TEXT, answers_json TEXT, last_block_id TEXT, started_at TEXT, completed_at TEXT, archived_at TEXT, created TEXT, updated TEXT);
		CREATE TABLE form_assets(id TEXT PRIMARY KEY, form_id TEXT, kind TEXT, sha256 TEXT, storage_key TEXT, mime_type TEXT, size_bytes INTEGER, archived_at TEXT, created TEXT, updated TEXT);
		CREATE TABLE form_events(id TEXT PRIMARY KEY, form_id TEXT, event_type TEXT, actor TEXT, reported_agent TEXT, detail_json TEXT, created TEXT);
		CREATE VIRTUAL TABLE forms_fts USING fts5(title);
		INSERT INTO users VALUES ('account00000001','account@example.localhost','hash-a','key-a');
		INSERT INTO forms VALUES ('form00000000001','Customer Survey','customer-survey','published','paper','','{}',1,'2026-01-01','','https://flow.example.test/hooks/forms','whsec_secret_123','generic',202,'','2026-01-01T00:00:00Z','2026-01-01','2026-01-01');
		INSERT INTO form_responses VALUES ('resp00000000001','form00000000001','secret-hash','completed','','{"q1":"great"}','','2026-01-01','2026-01-01','','2026-01-01','2026-01-01');
		INSERT INTO forms_fts(title) SELECT title FROM forms;`); err != nil {
		t.Fatal(err)
	}
	queryCfg := sqlread.Config{Tables: cfg.Tables, Timeout: time.Duration(cfg.TimeoutMS) * time.Millisecond, MaxRows: cfg.MaxRows, MaxBytes: cfg.MaxBytes}
	engine, err := sqlread.New(path, queryCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	ctx := context.Background()

	r, err := engine.Query(ctx, "SELECT title, slug FROM forms ORDER BY created")
	if err != nil || len(r.Rows) != 1 || r.Rows[0][0] != "Customer Survey" {
		t.Fatalf("allowlisted read: %#v %v", r.Rows, err)
	}
	if r, err := engine.Query(ctx, "SELECT median(length(title)), sqrt(4) FROM forms"); err != nil || len(r.Rows) != 1 {
		t.Fatalf("math and percentile functions: %#v %v", r.Rows, err)
	}

	denied := []string{
		"SELECT notify_webhook_url FROM forms",
		"SELECT notify_webhook_secret FROM forms",
		"SELECT token_hash FROM form_responses",
		"SELECT * FROM dbstat",
		"SELECT * FROM pragma_table_info('forms')",
		"SELECT * FROM pragma_compile_options",
		"SELECT * FROM sqlite_schema",
		"SELECT * FROM sqlite_master",
		"SELECT * FROM forms_fts",
		"SELECT * FROM forms_fts_data",
		"SELECT * FROM users",
		"INSERT INTO forms(id, title) VALUES ('x', 'y')",
		"UPDATE forms SET title = 'changed'",
		"DELETE FROM forms",
		"DROP TABLE forms",
		"ATTACH DATABASE ':memory:' AS other",
		"VACUUM INTO 'copy.db'",
		"SELECT 1; DELETE FROM forms",
	}
	for _, query := range denied {
		if r, err := engine.Query(ctx, query); err == nil {
			t.Errorf("reader allowed %q: %#v", query, r.Rows)
		}
	}
}
