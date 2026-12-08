# PocketContext Forms

Single-binary conversational forms workspace built on [pocketcontext-core](https://github.com/pocketcontext-labs/pocketcontext-core) (`v0.4.2`), with a Vite + React 19 + [UI SDK](https://ui-sdk.dev/) frontend and unified PocketContext Drop guest support.

## Features

- **Conversational & classic form builder**: 11 screen/question types (`welcome`, `short_text`, `long_text`, `email`, `number`, `date`, `multiple_choice`, `checkboxes`, `dropdown`, `yes_no`, `end`), choice of **Conversational** (one question at a time) or **Classic** (all questions on one screen) layout, split-pane editor with live Mobile / Tablet / Monitor preview, 9 built-in theme presets plus per-form custom appearance overrides (colors, transparent embed background, bundled IBM Plex Sans / serif / monospace fonts, corner radius), logo and per-screen image placement, 600ms debounced autosave.
- **Public runner (`/f/{slug}`)**: Isolated public Vite entry point supporting both conversational (`ScreenView`) and classic (`ClassicFormView`) layouts, preloaded same-origin `/f/{slug}/theme.css` stylesheet, strict `style-src 'self'` CSP, seamless `<iframe>` embed mode (`?embed=1` with compact spacing, optional transparent background, and `pocketcontext-forms:resize` height `postMessage`), keyboard shortcuts (`Enter`, `A`–`Z`, `Y`/`N`), incremental or batch response saving with drop-off analytics, pre-body rate limiting, concurrency cap, and honeypot protection.
- **Responses & analytics**: Cross-form **All Responses** page (`#/responses`) with form, status, date-range, and search filters plus per-form Started / Completed / Completion % and top drop-off stats (excluding archived forms), response detail modal, RFC-4180 CSV export, and archive-never-purge history.
- **Agent-native via MCP & CLI**: Built-in **Connect & MCP** screen (`#/connect`) with remote MCP OAuth 2.1 endpoint (`forms_read`, `forms_write`, `forms_query`, `forms_search`, `forms_schema`), branded OAuth consent page, connected app management, owner-managed native desktop OAuth redirect exceptions (e.g. Cursor), CLI, and embedded agent skill. Agents can draft, edit, publish, unpublish, and analyze forms.
- **Backups & Drop parity**: Portable `drop-backup/v1` ZIP backup/restore (`backup`, `restore [--unpublish-all]`, `GET /api/forms/portable-backup`) plus unified Linux/amd64 PocketContext Drop guest (`forms_drop`, `drop/v2`, `identity_login_v1`, `platform_backup_v1`, Litestream, S3 assets).

## Quick start

```sh
make ui
make build
./bin/pocketcontext-forms init --db ./forms.db
./bin/pocketcontext-forms open --db ./forms.db
```

## Build the PocketContext Drop guest (Linux/amd64)

```sh
drop/build.sh --version 0.1.0
./drop/build/pocketcontext-forms-drop-linux-amd64 --drop-manifest
```
