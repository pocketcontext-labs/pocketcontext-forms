# PocketContext Forms

Single-owner conversational forms, themes, and responses workspace built as one Go binary (`pocketcontext-forms`) on `pocketcontext-core v0.4.2`, also shipping the Linux/amd64 PocketContext Drop guest (`pocketcontext-forms-drop-linux-amd64`) behind the `linux && forms_drop` build tag. Read `README.md`, `docs/data-model.md`, and `drop/README.md` before changes.

- Keep the project to `forms.db`, `storage/`, `pocketcontext-forms.json`, and the binary. Everything machine-specific belongs in the per-machine cache. Never open the synced database directly; always use `pocketcontext-core`'s copy-in + `VACUUM INTO` atomic write-back and explicit `recover`.
- All server hooks and migrations are native Go (zero PocketBase JSVM / goja; `internal/appconfig/hooks_test.go` enforces it).
- Auth stays on for every owner/agent route. Public anonymous routes are strictly limited to published form pages (`/f/{slug}`), their generated theme stylesheets (`/f/{slug}/theme.css`), their raster assets (`/f/{slug}/assets/{assetId}`), public form JSON (`/api/forms/public/{slug}`), signed PoW anti-spam challenges (`/api/forms/public/{slug}/challenge`), and pre-body rate-limited submission writes (`/api/forms/public/{slug}/start`, `/api/forms/public/{slug}/answer`). Draft, archived, and unknown slugs return the identical neutral 404.
- Generic PocketBase REST collection routes stay off the public allowlist; owner and agent writes go through `/api/forms/write` and `/api/forms/agent-write` (agents may create, edit, reorder, publish, unpublish, and archive forms, with strict server-side validation and immutable `form_events` audit logs).
- Public runner (`ui/public.html`) compiles zero admin/auth code, zero `PocketBase` SDK, and zero `createAgent` bridge, and runs under strict `style-src 'self'` CSP via `data-theme` tokens with raster-only uploaded images (PNG, JPEG, WebP, GIF; no SVG).
- Portable backups use `drop-backup/v1` ZIP (`backup` / `restore [--unpublish-all]` CLI, `GET /api/forms/portable-backup`, and Drop `platform_backup_v1`). Published forms stay `published` on restore unless `--unpublish-all` is passed.
- Keep `pocketcontext-core` pinned to an exact tag in `go.mod` (no `replace`). Keep `build-tags.txt` identical to `pocketcontext-core`.
- Keep `tests/name_check.py` and `tests/identity_check.py` passing on the repository and built binaries.
- Never commit `bin/`, `ui/dist/`, `drop/build/`, `internal/dropsupervisor/assets/litestream-linux-amd64.gz`, databases, secrets, or real user data.
