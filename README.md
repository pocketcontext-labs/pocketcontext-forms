# PocketContext Forms

Single-binary conversational forms workspace built on [pocketcontext-core](https://github.com/pocketcontext-labs/pocketcontext-core) (`v0.4.1`), with a Vite + React 19 + [UI SDK](https://ui-sdk.dev/) frontend and unified PocketContext Drop guest support.

## Features

- **Conversational form builder**: 11 screen/question types (`welcome`, `short_text`, `long_text`, `email`, `number`, `date`, `multiple_choice`, `checkboxes`, `dropdown`, `yes_no`, `end`), split-pane editor with live Mobile / Tablet / Monitor preview, 9 themes, logo and per-screen image placement, 600ms debounced autosave.
- **Public runner (`/f/{slug}`)**: Isolated public Vite entry point sharing `ScreenView` with the builder preview, strict `style-src 'self'` CSP, optional `<iframe>` embedding, keyboard shortcuts (`Enter`, `A`–`Z`, `Y`/`N`), incremental response saving with drop-off analytics, pre-body rate limiting, concurrency cap, and honeypot protection.
- **Responses & analytics**: Started / Completed / Completion % + top drop-off question, search, pagination, response detail modal, RFC-4180 CSV export, and archive-never-purge history.
- **Agent-native via MCP & CLI**: Remote MCP + OAuth 2.1 (`forms_read`, `forms_write`, `forms_query`, `forms_search`, `forms_schema`), CLI, and embedded agent skill. Agents can draft, edit, publish, unpublish, and analyze forms.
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
