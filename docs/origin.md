# Origin and maintenance

PocketContext Forms (`pocketcontext-forms`) was derived from
`pocketcontext-labs/pocketcontext-template` release `0.5.0` (commit
`20c07128fa373c0c216601645a85bf5bc86bb2ff`, 2026-12-06) and upgraded to
`pocketcontext-core` `v0.4.1` with unified PocketContext Drop guest and
`drop-backup/v1` portable backup patterns from `pocketcontext-atlas` `v0.27.2`
and `pocketcontext-crew` `v0.47.1`.

- **Kept:** `pocketcontext-core` single-binary architecture, sync-safe SQLite
  handling, local/tunnel/native-HTTPS/hosted serving, MCP + OAuth 2.1,
  vendored SQL/search server in `internal/pocketcontext/` (see
  `internal/pocketcontext/VENDORED.md`), `build-tags.txt`, `tests/identity_check.py`,
  and `tests/name_check.py`.
- **Renamed:** All template identity fields, executable (`pocketcontext-forms`),
  default port (`8100`), environment prefix (`POCKETCONTEXT_FORMS_*`), skill,
  installer, and workflow names.
- **Replaced:** The placeholder data model was replaced from scratch with
  clean-room forms collections (`forms`, `form_blocks`, `form_responses`,
  `form_assets`, `form_events`, `form_idempotency`), custom owner/agent APIs,
  a locked-down public form runner (`/f/{slug}`), and a Vite + React 19 +
  UI SDK (`@ui-sdk/core` + `@ui-sdk/react`) frontend.
- **Added:** Unified Linux/amd64 PocketContext Drop guest (`forms_drop`),
  embedded Litestream supervisor, `dropfiles` S3 asset storage, `platform_backup_v1`,
  and CLI/HTTP portable `drop-backup/v1` backup/restore.

Security fixes in `pocketcontext-template`, `pocketcontext-core`,
`pocketcontext-atlas`, `pocketcontext-crew`, and `internal/pocketcontext/` must
be reviewed and ported deliberately.
