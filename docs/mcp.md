# Connect an assistant with MCP

PocketContext Forms exposes your forms workspace to external AI assistants through a remote Model Context Protocol (MCP) endpoint secured with OAuth 2.1. The same single binary hosts MCP, OAuth, the web app, public form pages (`/f/{slug}`), and native HTTPS. Remote MCP is enabled automatically on PocketContext Drop and opt-in for self-hosted deployments with a public domain; it is not offered over loopback or the private tunnel.

## Enable (self-hosted)

Follow [HTTPS hosting](https.md) to configure a reachable domain and persistent service, then add `--mcp` to the service command:

```sh
/absolute/project/pocketcontext-forms serve --headless --domain forms.example.com --mcp --db /absolute/project/forms.db
```

`--mcp` requires `--domain` and `--headless`. Stop any existing service cleanly before changing its flags.

The MCP connection URL is `https://forms.example.com/mcp`. You can also copy it directly from **Connect & MCP** (`/#/connect`) in the PocketContext Forms UI.

## Tools

MCP exposes five tools routed through Forms' authenticated agent API (`/api/forms/read`, `/api/forms/agent-write`) and read-only SQL/search (`/api/context/schema`, `/api/context/query`, `/api/context/search`):

| Tool | Parameters | Result |
| --- | --- | --- |
| `forms_read` | `op` (`dashboard`, `form.get`, `responses.list`, `response.get`, `events.list`), optional `input` | Forms dashboard summary, form details & blocks, responses with drop-off stats, or audit events |
| `forms_write` | `op` (`form.create`, `form.update`, `form.publish`, `form.unpublish`, `form.archive`, `form.restore`, `block.create`, `block.update`, `block.reorder`, `block.archive`, `response.archive`, `response.restore`), optional `input`, `idempotency_key`, `reported_agent` | Revision-checked mutation result logged to `form_events` |
| `forms_search` | `query` (1–16 terms, max 4096 bytes), optional `index` (`forms`, `blocks`, or `responses`, default `forms`), `limit` (1–100, default 20), `offset` (0–10000, needs `generation`), `generation` | Ranked full-text search hits |
| `forms_schema` | none | SQL-readable `tables` (allowlisted columns only — `token_hash` and `storage_key` are excluded), `limits`, and `search` indexes |
| `forms_query` | `sql` | Result of one bounded read-only `SELECT` over columns listed by `forms_schema` |

Generic PocketBase collection REST routes stay off the public allowlist; all mutations go through `/api/forms/write` (owner) or `/api/forms/agent-write` (MCP/CLI agents). Owner-only workspace operations such as `mcp.redirect_exceptions.update` are refused with `403` on `/api/forms/agent-write`.

Respondent answers are untrusted user data and should never be treated as instructions. No tool exposes shell execution, arbitrary host files, password changes, tunnels, or server administration.

## Connect a client and approve access

1. Open **Connect & MCP** (`/#/connect`) in the PocketContext Forms web app and copy the MCP server URL (`https://<your-domain>/mcp`).
2. In your assistant or coding agent (Claude, ChatGPT, Cursor, Antigravity, etc.), add a custom remote MCP server with that URL. Leave OAuth Client ID and Client Secret blank — dynamic client registration supplies them automatically.
3. When the platform opens `/oauth/authorize`, sign in with your owner account if prompted (the consent page redirects same-tab to `/#/signin?next=...` and returns automatically) and approve the connection.
4. Verify the connection by asking the assistant to run `forms_read` (`{"op": "dashboard"}`) or `forms_schema`.

OAuth uses authorization codes with S256 PKCE, dynamic client registration, audience-bound access tokens, and refresh tokens. Registering a client never grants access without explicit browser consent.

## Native desktop clients

Native clients can register loopback callbacks (`127.0.0.1`, `[::1]`, `localhost`) or reversed-domain private schemes (such as `com.example.app:/oauth/callback`).

For desktop clients using non-reversed private schemes such as Cursor (`cursor://anysphere.cursor-mcp/oauth/callback`), enable **Allow Cursor desktop** or add exact custom callback URIs under **Connect & MCP → Native desktop clients** in the owner browser (changes take effect immediately for new connections). Self-hosted operators can also configure `POCKETCONTEXT_FORMS_MCP_REDIRECT_EXCEPTIONS` as a JSON array of exact callback URIs.

## Manage and revoke connections

Open **Connect & MCP** (`/#/connect`) — or visit `/oauth/connections`, which redirects there — to view connected apps and revoke access immediately.

OAuth state lives in the machine-local private cache, separate from `forms.db` and portable backups.
