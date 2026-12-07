# PocketContext Forms Data Model

PocketContext Forms uses native Go PocketBase migrations (`internal/appconfig/migrations.go` and `internal/formsruntime/migrations.go`) with zero JSVM/goja linkage.

## Collections

1. **`users`** — Single hidden owner account (`appserver.AccountsSingle`).
2. **`forms`** — `title`, `slug` (unique, `^[a-z0-9]+(-[a-z0-9]+)*$`, 3–60 chars), `status` (`draft` | `published` | `archived`), `theme` (9 built-in themes), `logo_asset_id`, `settings_json` (`showProgress`, `allowEmbed`), `revision`, `published_at`, `archived_at`.
3. **`form_blocks`** — `form_id`, `position`, `type` (11 block types), `title`, `description`, `required`, `image_asset_id`, `options_json` (`choices`, `placeholder`, `maxLength`, `buttonLabel`, `imageSide`), `archived_at`.
4. **`form_responses`** — `form_id`, `token_hash` (hidden, excluded from SQL), `status` (`started` | `completed`), `answers_json`, `last_block_id`, `started_at`, `completed_at`, `archived_at`.
5. **`form_assets`** — `form_id`, `kind` (`logo` | `block_image`), `sha256`, `storage_key` (hidden, excluded from SQL), `mime_type` (raster only: PNG, JPEG, WebP, GIF), `size_bytes` (<= 2 MiB), `archived_at`.
6. **`form_events`** — Immutable append-only audit log (`form_id`, `event_type`, `actor`, `reported_agent`, `detail_json`).
7. **`form_idempotency`** — Internal write idempotency table (excluded from SQL).

## SQL & Search Policy (`server.json`)

- Read-only SQL exposes allowlisted columns on `forms`, `form_blocks`, `form_responses` (excluding `token_hash`), `form_assets` (excluding `storage_key`), and `form_events`.
- FTS5 indexes: `forms`, `blocks`, `responses`.
