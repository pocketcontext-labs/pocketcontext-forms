package formsruntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pocketcontext-labs/pocketcontext-core/atomicfile"
)

// AssetRemoteBackend allows Drop deployments to replicate and fetch immutable
// form assets (logos, screen images) in S3 alongside local storage/.
type AssetRemoteBackend interface {
	Put(ctx context.Context, sha256Hex string, data []byte) error
	Get(ctx context.Context, sha256Hex string) ([]byte, error)
}

const assetRemoteBackendStoreKey = "forms.asset.remoteBackend"

// SetAssetRemoteBackend attaches an optional remote object store (used by Drop).
func SetAssetRemoteBackend(app core.App, b AssetRemoteBackend) {
	if b != nil {
		app.Store().Set(assetRemoteBackendStoreKey, b)
	}
}

func assetRemoteBackend(app core.App) AssetRemoteBackend {
	b, _ := app.Store().Get(assetRemoteBackendStoreKey).(AssetRemoteBackend)
	return b
}

var allowedRasterMIMEs = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

func detectRasterMIME(data []byte) (string, error) {
	if len(data) == 0 {
		return "", errors.New("empty image file")
	}
	if len(data) > MaxAssetBytes {
		return "", fmt.Errorf("image exceeds %d bytes", MaxAssetBytes)
	}
	mime := http.DetectContentType(data)
	// Never allow SVG or HTML-like payloads on the application origin.
	if _, ok := allowedRasterMIMEs[mime]; !ok {
		return "", fmt.Errorf("unsupported image type %q (allowed: PNG, JPEG, WebP, GIF)", mime)
	}
	return mime, nil
}

func assetLocalPath(projectDir, storageKey string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(storageKey))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", errors.New("invalid asset storage key")
	}
	return filepath.Join(projectDir, "storage", clean), nil
}

func writeAssetBytes(ctx context.Context, app core.App, projectDir, shaHex string, data []byte) (string, error) {
	storageKey := filepath.ToSlash(filepath.Join("forms-assets", shaHex))
	localPath, err := assetLocalPath(projectDir, storageKey)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(localPath), 0700); err != nil {
		return "", err
	}
	if _, err := os.Stat(localPath); errors.Is(err, os.ErrNotExist) {
		if err := atomicfile.WriteAtomic(localPath, data, 0600); err != nil {
			return "", err
		}
	}
	if remote := assetRemoteBackend(app); remote != nil {
		if err := remote.Put(ctx, shaHex, data); err != nil {
			return "", fmt.Errorf("replicate asset to remote store: %w", err)
		}
	}
	return storageKey, nil
}

func readAssetBytes(ctx context.Context, app core.App, projectDir, storageKey, shaHex string) ([]byte, error) {
	localPath, err := assetLocalPath(projectDir, storageKey)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(localPath)
	if err == nil {
		return data, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	remote := assetRemoteBackend(app)
	if remote == nil {
		return nil, os.ErrNotExist
	}
	data, err = remote.Get(ctx, shaHex)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != shaHex {
		return nil, errors.New("remote asset digest mismatch")
	}
	_ = os.MkdirAll(filepath.Dir(localPath), 0700)
	_ = atomicfile.WriteAtomic(localPath, data, 0600)
	return data, nil
}

func registerAssetRoutes(e *core.ServeEvent, projectDir string) {
	// Owner upload: multipart/form-data with fields form_id, kind (logo|block_image), file
	e.Router.POST("/api/forms/asset", func(re *core.RequestEvent) error {
		re.Response.Header().Set("Cache-Control", "no-store")
		re.Request.Body = http.MaxBytesReader(re.Response, re.Request.Body, MaxAssetBytes+65536)
		if err := re.Request.ParseMultipartForm(1 << 20); err != nil {
			return re.BadRequestError("Invalid image upload (max 2 MiB).", err)
		}
		if re.Request.MultipartForm != nil {
			defer re.Request.MultipartForm.RemoveAll()
		}
		formID := strings.TrimSpace(re.Request.FormValue("form_id"))
		kind := strings.TrimSpace(re.Request.FormValue("kind"))
		if formID == "" || (kind != "logo" && kind != "block_image") {
			return re.BadRequestError("form_id and kind (logo or block_image) are required.", nil)
		}
		form, err := re.App.FindRecordById("forms", formID)
		if err != nil || form.GetString("archived_at") != "" {
			return re.NotFoundError("Form not found.", nil)
		}
		file, _, err := re.Request.FormFile("file")
		if err != nil {
			return re.BadRequestError("Image file is required.", err)
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, MaxAssetBytes+1))
		if err != nil {
			return re.BadRequestError("Could not read uploaded image.", err)
		}
		mimeType, err := detectRasterMIME(data)
		if err != nil {
			return re.BadRequestError(err.Error(), nil)
		}
		sum := sha256.Sum256(data)
		shaHex := hex.EncodeToString(sum[:])
		storageKey, err := writeAssetBytes(re.Request.Context(), re.App, projectDir, shaHex, data)
		if err != nil {
			return re.InternalServerError("Could not store image.", err)
		}
		col, err := re.App.FindCollectionByNameOrId("form_assets")
		if err != nil {
			return re.InternalServerError("Assets collection missing.", err)
		}
		rec := core.NewRecord(col)
		rec.Set("form_id", form.Id)
		rec.Set("kind", kind)
		rec.Set("sha256", shaHex)
		rec.Set("storage_key", storageKey)
		rec.Set("mime_type", mimeType)
		rec.Set("size_bytes", len(data))
		if err := re.App.Save(rec); err != nil {
			return re.InternalServerError("Could not save asset record.", err)
		}
		recordEvent(re.App, form.Id, "asset.uploaded", "owner", "", map[string]any{
			"asset_id": rec.Id, "kind": kind, "mime_type": mimeType, "size_bytes": len(data),
		})
		return re.JSON(http.StatusOK, map[string]any{
			"id":         rec.Id,
			"form_id":    form.Id,
			"kind":       kind,
			"mime_type":  mimeType,
			"size_bytes": len(data),
			"url":        "/api/forms/asset/" + rec.Id,
		})
	}).Bind(apis.RequireAuth("users"))

	// Authenticated owner asset fetch (works for drafts too)
	e.Router.GET("/api/forms/asset/{id}", func(re *core.RequestEvent) error {
		id := strings.TrimSpace(re.Request.PathValue("id"))
		rec, err := re.App.FindRecordById("form_assets", id)
		if err != nil || rec.GetString("archived_at") != "" {
			return re.NotFoundError("Asset not found.", nil)
		}
		data, err := readAssetBytes(re.Request.Context(), re.App, projectDir, rec.GetString("storage_key"), rec.GetString("sha256"))
		if err != nil {
			return re.NotFoundError("Asset data unavailable.", nil)
		}
		serveSandboxedImage(re, data, rec.GetString("mime_type"), "private, max-age=3600")
		return nil
	}).Bind(apis.RequireAuth("users"))

	// Public asset fetch (published form only)
	e.Router.GET("/f/{slug}/assets/{assetId}", func(re *core.RequestEvent) error {
		slug := strings.TrimSpace(re.Request.PathValue("slug"))
		assetID := strings.TrimSpace(re.Request.PathValue("assetId"))
		if ValidateSlug(slug) != nil || assetID == "" {
			return re.NotFoundError("Not found.", nil)
		}
		form, err := findPublishedFormBySlug(re.App, slug)
		if err != nil {
			return re.NotFoundError("Not found.", nil)
		}
		rec, err := re.App.FindFirstRecordByFilter("form_assets", "id = {:id} && form_id = {:fid} && archived_at = ''", dbx.Params{"id": assetID, "fid": form.Id})
		if err != nil {
			return re.NotFoundError("Not found.", nil)
		}
		data, err := readAssetBytes(re.Request.Context(), re.App, projectDir, rec.GetString("storage_key"), rec.GetString("sha256"))
		if err != nil {
			return re.NotFoundError("Not found.", nil)
		}
		serveSandboxedImage(re, data, rec.GetString("mime_type"), "public, max-age=3600")
		return nil
	})
}

func serveSandboxedImage(re *core.RequestEvent, data []byte, mimeType, cacheControl string) {
	if _, ok := allowedRasterMIMEs[mimeType]; !ok {
		mimeType = "application/octet-stream"
	}
	h := re.Response.Header()
	h.Set("Content-Type", mimeType)
	h.Set("Content-Length", fmt.Sprintf("%d", len(data)))
	h.Set("Cache-Control", cacheControl)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	re.Response.WriteHeader(http.StatusOK)
	_, _ = io.Copy(re.Response, bytes.NewReader(data))
}
