# Hosting a derived product on PocketContext Drop

The template itself ships only local, tunnel, and native-HTTPS/MCP modes. When a product derived from this template also wants to run as a single-binary Linux/amd64 guest on [PocketContext Drop](https://github.com/pocketcontext-labs/pocketcontext-drop) (either as a private developer app or in the official catalog), follow the manifest and isolation contract below.

## 1. Isolate Drop support behind a Linux build tag

Keep Drop-specific code (supervisor, lifecycle hooks, S3/Litestream replication, or Drop-only packages) behind a dedicated build tag such as `//go:build linux && <app>_drop`, with a stub `drop_default.go` (`//go:build !linux || !<app>_drop`) so self-hosted binaries for Linux, macOS, and Windows stay free of Drop runtime dependencies.

See `pocketcontext-crew` (`crew_drop`) and `pocketcontext-atlas` (`atlas_drop`) for complete unified-repository references that publish both self-hosted archives and a static Linux/amd64 Drop guest binary from a single tagged release.

## 2. Implement `--drop-manifest` (`drop.manifest/v1`)

When invoked with `--drop-manifest`, the Linux/amd64 static guest binary must print one deterministic JSON object (at most 16 KiB) to stdout without reading network, environment, or disk state and exit `0`:

```json
{
  "schema": "drop.manifest/v1",
  "app": "my-app",
  "version": "1.0.0",
  "http_port": 8080,
  "hook_port": 8081,
  "health": "tcp",
  "hooks": ["suspend", "resume", "terminate"],
  "requires": ["persistent_volume", "verified_owner_email", "sign_in_email"],
  "optional": ["s3_replica", "identity_login_v1"],
  "minimum": {"memory_mib": 512, "cpu_quarters": 1, "disk_mib": 1024}
}
```

- `app`: lowercase slug (3–32 characters).
- `http_port` / `hook_port`: set `hook_port: 0` and `"hooks": []` if your app does not expose lifecycle hooks.
- Runtime features (`requires` or `optional`): `persistent_volume`, `verified_owner_email`, `sign_in_email`, `s3_replica`, `identity_login_v1`.
- Optional control capabilities (require a distinct `hook_port`): `platform_backup_v1`, `cron_webhook_v1`.

## 3. Federated Drop sign-in (`identity_login_v1`)

Declaring `"identity_login_v1"` in `optional` or `requires` opts any catalog or private developer app into automatic Drop owner sign-in on Drop 0.26.0+:

- Put `"identity_login_v1"` in `optional` if the guest can still sign in with a fallback (such as email codes) when no issuer is configured.
- Put `"identity_login_v1"` in `requires` if Drop sign-in is mandatory; Drop refuses deployment with `409 identity_unavailable` when no guest identity issuer is configured.

When enabled, Drop injects a platform-managed JSON string into `POCKETCONTEXT_IDENTITY_LOGIN` (and rejects user mutations of that variable through `app.set` or `secret.set`):

```json
{
  "issuer": "https://drop.example",
  "authorization_url": "https://drop.example/",
  "token_url": "https://drop.example/oidc/token",
  "subject": "<drop-owner-user-id>",
  "key_id": "<rsa-key-id>",
  "public_key": "<base64-pkix-der-rsa-public-key>"
}
```

Drop directs **Open app** to `https://<hostname>/api/drop/sign-in` and authorizes exact OIDC callbacks to `https://<hostname>/` for `client_id` equal to the Drop app ID and `sub` equal to the active, verified Drop owner:

1. Allow `GET` and `POST` on `/api/drop/sign-in` in the app's public route policy only when hosted/Drop mode is active.
2. On `GET /api/drop/sign-in`, generate `state`, `nonce` (1–256 chars), and PKCE `S256` (`code_verifier` of 43–128 `[A-Za-z0-9._~-]` chars, 43-char `code_challenge = base64url_no_pad(sha256(code_verifier))`), store them in a short-lived `HttpOnly; Secure; SameSite=Lax` cookie, and redirect to `authorization_url` with `client_id`, `redirect_uri=https://<hostname>/`, `response_type=code`, `response_mode=fragment`, `scope=openid`, `code_challenge`, `code_challenge_method=S256`, `nonce`, and `state`.
3. Drop redirects back to `https://<hostname>/#code=...&state=...` with a single-use 90-second code.
4. Exchange the code at `token_url` (`POST application/x-www-form-urlencoded` with `grant_type=authorization_code`, `client_id`, `redirect_uri`, `code`, `code_verifier`), verify the RS256 `id_token` locally against `public_key` and `key_id` (`iss`, `sub`, `aud`, `nonce`, `exp`, `iat`), and issue a normal local session. `pocketcontext-core` 0.3.3+ provides this hosted federated sign-in flow when `Hosted.IdentityLogin` is wired.

Existing guest sessions and fallback sign-in remain independent of Drop control-plane availability.
