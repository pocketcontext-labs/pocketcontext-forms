//go:build linux && forms_drop

package workspacecopy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestPlatformBackupAndRestoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "project")
	liveDir := filepath.Join(root, "private", "live")
	_ = os.MkdirAll(filepath.Join(projectDir, "storage", "forms-assets"), 0700)
	_ = os.MkdirAll(liveDir, 0700)

	assetBytes := []byte("fake-png-bytes-for-backup-test")
	sum := sha256.Sum256(assetBytes)
	shaHex := hex.EncodeToString(sum[:])
	if err := os.WriteFile(filepath.Join(projectDir, "storage", "forms-assets", shaHex), assetBytes, 0600); err != nil {
		t.Fatal(err)
	}

	liveDB := filepath.Join(liveDir, "data.db")
	db, err := sql.Open("sqlite3", liveDB)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		CREATE TABLE _collections (id TEXT PRIMARY KEY, name TEXT, type TEXT, options TEXT);
		CREATE TABLE _params (id TEXT PRIMARY KEY, value TEXT, created TEXT, updated TEXT);
		CREATE TABLE users (id TEXT PRIMARY KEY, email TEXT, tokenKey TEXT, created TEXT);
		CREATE TABLE _forms_drop_identity (app_id TEXT PRIMARY KEY NOT NULL);
		CREATE TABLE forms (id TEXT PRIMARY KEY, slug TEXT, status TEXT);
		CREATE TABLE form_assets (id TEXT PRIMARY KEY, form_id TEXT, storage_key TEXT, sha256 TEXT, size_bytes INTEGER, archived_at TEXT);
		INSERT INTO users VALUES ('u1', 'old@example.test', 'tok1', '2026-01-01');
		INSERT INTO _forms_drop_identity VALUES ('d-111111111111111');
		INSERT INTO forms VALUES ('f1', 'contact', 'published');
		INSERT INTO form_assets VALUES ('a1', 'f1', 'forms-assets/` + shaHex + `', '` + shaHex + `', ` + string(rune('0')) + `, '');
	`); err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`UPDATE form_assets SET size_bytes = ? WHERE id = 'a1'`, len(assetBytes))
	_ = db.Close()

	src := Platform{
		Root:       root,
		Live:       liveDB,
		Project:    filepath.Join(projectDir, "forms.db"),
		AppID:      "d-111111111111111",
		OwnerEmail: "old@example.test",
	}
	var buf bytes.Buffer
	if err := src.WithArchive(context.Background(), func(f *os.File) error {
		_, err := buf.ReadFrom(f)
		return err
	}); err != nil {
		t.Fatalf("WithArchive: %v", err)
	}

	// Stage into a fresh destination Drop app and verify published status & asset preserved.
	dstRoot := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dstRoot, "project"), 0700)
	dst := Platform{
		Root:       dstRoot,
		Live:       filepath.Join(dstRoot, "private", "live", "data.db"),
		Project:    filepath.Join(dstRoot, "project", "forms.db"),
		AppID:      "d-222222222222222",
		OwnerEmail: "new@example.test",
	}
	if err := dst.StagePlatform(context.Background(), "job-1", "backup", bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatalf("StagePlatform: %v", err)
	}
	restoredDB := filepath.Join(dstRoot, "owner-restore", "data.db")
	rdb, err := sql.Open("sqlite3", restoredDB)
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()
	var email, status, appID string
	_ = rdb.QueryRow("SELECT email FROM users").Scan(&email)
	_ = rdb.QueryRow("SELECT status FROM forms WHERE id='f1'").Scan(&status)
	_ = rdb.QueryRow("SELECT app_id FROM _forms_drop_identity").Scan(&appID)
	if email != "new@example.test" || status != "published" || appID != "d-222222222222222" {
		t.Fatalf("unexpected restored state: email=%q status=%q appID=%q", email, status, appID)
	}
	gotAsset, err := os.ReadFile(filepath.Join(dstRoot, "project", "storage", "forms-assets", shaHex))
	if err != nil || !bytes.Equal(gotAsset, assetBytes) {
		t.Fatalf("restored asset mismatch: err=%v", err)
	}
}
