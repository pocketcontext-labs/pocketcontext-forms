package formsruntime

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pocketcontext-labs/pocketcontext-core/appserver"
	"github.com/pocketcontext-labs/pocketcontext-core/portablebackup"
	"github.com/pocketcontext-labs/pocketcontext-core/sqliteuri"
	"github.com/pocketcontext-labs/pocketcontext-forms/internal/buildinfo"
)

const portableBackupExtraHook = "forms.portable.extraAssets"

// ExtraAssetProvider optionally hydrates remote Drop S3 assets into a
// portable backup archive.
type ExtraAssetProvider func(ctx context.Context, app core.App, liveDB, projectDir string) ([]portablebackup.ExtraFile, func(), error)

// SetPortableBackupExtraAssets attaches an optional provider used by Drop.
func SetPortableBackupExtraAssets(app core.App, fn ExtraAssetProvider) {
	if fn != nil {
		app.Store().Set(portableBackupExtraHook, fn)
	}
}

var portableBackupExportMu sync.Mutex

func registerPortableBackupRoute(e *core.ServeEvent) {
	e.Router.GET("/api/forms/portable-backup", func(re *core.RequestEvent) error {
		re.Response.Header().Set("Cache-Control", "no-store")
		re.Response.Header().Set("X-Content-Type-Options", "nosniff")
		if !portableBackupExportMu.TryLock() {
			return re.Error(http.StatusTooManyRequests, "A portable backup export is already in progress.", nil)
		}
		defer portableBackupExportMu.Unlock()
		p, _ := re.App.Store().Get(portableBackupProjectStore).(*appserver.Project)
		if p == nil {
			return re.Error(http.StatusServiceUnavailable, "Portable backup is unavailable on this server.", nil)
		}
		tmpDir, err := os.MkdirTemp(p.Cache, ".portable-export-")
		if err != nil {
			return re.InternalServerError("Could not prepare portable backup.", err)
		}
		defer os.RemoveAll(tmpDir)
		outPath := filepath.Join(tmpDir, "forms-backup.zip")
		liveDB := appserver.NewStore(p).LivePath()
		if _, err := os.Stat(liveDB); errors.Is(err, os.ErrNotExist) {
			liveDB = filepath.Join(re.App.DataDir(), "data.db")
		}
		var extra []portablebackup.ExtraFile
		var cleanup func()
		if provider, ok := re.App.Store().Get(portableBackupExtraHook).(ExtraAssetProvider); ok && provider != nil {
			extra, cleanup, err = provider(re.Request.Context(), re.App, liveDB, filepath.Dir(p.DB))
			if err != nil {
				return re.Error(http.StatusServiceUnavailable, "Could not collect form assets for backup.", err)
			}
			if cleanup != nil {
				defer cleanup()
			}
		}
		if err := CreateFormsPortableBackup(re.Request.Context(), outPath, liveDB, filepath.Dir(p.DB), p.Cache, extra, portablebackup.DefaultMaxBytes); err != nil {
			if errors.Is(err, portablebackup.ErrArchiveTooLarge) {
				return re.Error(http.StatusRequestEntityTooLarge, "Backup exceeds the maximum archive size.", err)
			}
			return re.Error(http.StatusServiceUnavailable, "Could not create portable backup.", err)
		}
		f, err := os.Open(outPath)
		if err != nil {
			return re.InternalServerError("Could not read portable backup.", err)
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return re.InternalServerError("Could not stat portable backup.", err)
		}
		filename := fmt.Sprintf("forms-backup-%s.zip", time.Now().UTC().Format("20060102T150405Z"))
		re.Response.Header().Set("Content-Type", "application/zip")
		re.Response.Header().Set("Content-Length", fmt.Sprintf("%d", st.Size()))
		re.Response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		_, err = io.Copy(re.Response, f)
		return err
	}).Bind(apis.RequireAuth("users"))
}

// CreateFormsPortableBackup builds a drop-backup/v1 ZIP archive containing the
// scrubbed SQLite snapshot and all local/remote form assets under storage/.
func CreateFormsPortableBackup(ctx context.Context, dstPath, liveDB, projectDir, cacheDir string, extraLocal []portablebackup.ExtraFile, maxBytes int64) error {
	return portablebackup.Create(ctx, dstPath, portablebackup.CreateOptions{
		App:        "forms",
		Version:    buildinfo.Version,
		LiveDB:     liveDB,
		LocalDir:   projectDir,
		ExcludeLocal: []string{
			"forms.db",
		},
		StoreLocalPrefixes: []string{"storage"},
		ExtraLocal:         extraLocal,
		MaxBytes:           maxBytes,
		TempDir:            cacheDir,
		SanitizeDB:         sanitizeFormsBackupDB,
	})
}

func sanitizeFormsBackupDB(ctx context.Context, dbPath string) error {
	if err := portablebackup.ScrubPocketBaseAuthSnapshot(ctx, dbPath); err != nil {
		return err
	}
	u := sqliteuri.File(dbPath)
	u.RawQuery = "_busy_timeout=5000"
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	_, _ = db.ExecContext(ctx, `UPDATE forms_settings SET challenge_secret = '' WHERE challenge_secret != ''`)
	_, _ = db.ExecContext(ctx, `UPDATE forms SET notify_webhook_url = '', notify_webhook_secret = '', webhook_last_status = 0, webhook_last_error = '', webhook_last_delivery_at = ''`)
	return nil
}

// ReconcileRestoredOwner aligns a restored SQLite database with its destination
// environment's owner email. By default published forms remain published; pass
// unpublishAll=true (e.g. CLI `restore --unpublish-all`) for staging clones.
func ReconcileRestoredOwner(ctx context.Context, dbPath, targetEmail string, localMode, unpublishAll bool) error {
	u := sqliteuri.File(dbPath)
	u.RawQuery = "_busy_timeout=5000"
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	email := strings.ToLower(strings.TrimSpace(targetEmail))
	if email != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET email = ?, verified = 1`, email); err != nil {
			return fmt.Errorf("update restored owner email: %w", err)
		}
	}
	if localMode {
		_, _ = tx.ExecContext(ctx, `DROP TABLE IF EXISTS _forms_drop_identity`)
		_, _ = tx.ExecContext(ctx, `DROP TABLE IF EXISTS _forms_drop_restore_receipts`)
	}
	if unpublishAll {
		if _, err := tx.ExecContext(ctx, `UPDATE forms SET status = 'draft' WHERE status = 'published'`); err != nil {
			return fmt.Errorf("unpublish restored forms: %w", err)
		}
	}
	return tx.Commit()
}
