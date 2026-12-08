import { useCallback, useEffect, useState } from "react";
import {
  Check,
  Copy,
  Plug,
  Plus,
  RefreshCw,
  ShieldCheck,
  Terminal,
  Trash2,
} from "lucide-react";
import {
  api,
  type ConnectedApp,
  type ConnectionState,
} from "../api";
import { message } from "../errors";
import { CustomDomainCard } from "../components/CustomDomainCard";
import { Button, Switch, toast } from "../components/ui/primitives";

const CURSOR_CALLBACK_URI = "cursor://anysphere.cursor-mcp/oauth/callback";
const SKILL_COMMAND = "./pocketcontext-forms skill";

const MCP_TOOLS = [
  {
    name: "forms_read",
    desc: "Inspect dashboard stats, forms, blocks, responses, and audit events.",
  },
  {
    name: "forms_write",
    desc: "Create, edit, reorder, publish, unpublish, or archive forms, blocks, and responses.",
  },
  {
    name: "forms_query",
    desc: "Run bounded read-only SQL SELECT queries over allowlisted tables.",
  },
  {
    name: "forms_search",
    desc: "Full-text search across forms, blocks, and responses.",
  },
  {
    name: "forms_schema",
    desc: "Discover SQL-readable tables, columns, limits, and search indexes.",
  },
];

function CopyBox({
  value,
  label,
}: {
  value: string;
  label: string;
}) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      toast({ title: `${label} copied` });
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      toast({
        title: `Could not copy ${label.toLowerCase()}`,
        description: "Select the text and copy it manually.",
      });
    }
  };

  return (
    <div className="flex flex-col sm:flex-row sm:items-center gap-2 rounded-lg border border-[var(--pc-border-strong)] bg-[var(--pc-surface-subtle)] px-3 py-2">
      <code className="flex-1 min-w-0 break-all text-xs sm:text-sm font-mono text-[var(--pc-text)]">
        {value}
      </code>
      <Button
        variant="secondary"
        size="sm"
        className="self-start sm:self-auto"
        onClick={() => void handleCopy()}
      >
        {copied ? <Check size={14} /> : <Copy size={14} />}
        {copied ? "Copied" : "Copy"}
      </Button>
    </div>
  );
}

function ConnectedAppsCard() {
  const [apps, setApps] = useState<ConnectedApp[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [revokingId, setRevokingId] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const list = await api.connectedApps();
      setApps(list);
    } catch (e) {
      setError(message(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const handleRevoke = async (app: ConnectedApp) => {
    if (
      !window.confirm(
        `Disconnect "${app.name}"? It will lose MCP access immediately.`,
      )
    ) {
      return;
    }
    setRevokingId(app.id);
    setError("");
    try {
      await api.revokeConnectedApp(app.id);
      toast({ title: `${app.name} disconnected` });
      await load();
    } catch (e) {
      setError(message(e));
    } finally {
      setRevokingId("");
    }
  };

  return (
    <section className="pc-card p-4 sm:p-6 space-y-4" aria-label="Connected apps">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">Connected apps</h2>
          <p className="text-xs sm:text-sm text-[var(--pc-text-muted)] mt-0.5">
            Authorized OAuth clients that can read, query, and manage your forms through MCP.
          </p>
        </div>
        <Button
          variant="ghost"
          size="sm"
          disabled={loading}
          onClick={() => void load()}
        >
          <RefreshCw size={14} />
          Refresh
        </Button>
      </div>

      {error && (
        <p
          role="alert"
          className="text-sm rounded-lg px-3 py-2 bg-[var(--pc-danger-soft)] text-[var(--pc-danger)]"
        >
          {error}
        </p>
      )}

      {!error && loading && apps === null && (
        <p className="text-sm text-[var(--pc-text-muted)]">Loading connected apps…</p>
      )}

      {!error && apps !== null && apps.length === 0 && (
        <p className="text-sm text-[var(--pc-text-muted)]">No apps connected yet.</p>
      )}

      {apps && apps.length > 0 && (
        <ul className="divide-y divide-[var(--pc-border)] border-t border-[var(--pc-border)]">
          {apps.map((app) => (
            <li
              key={app.id}
              className="py-3 flex flex-wrap items-center justify-between gap-3"
            >
              <div className="min-w-0">
                <div className="text-sm font-medium text-[var(--pc-text)] truncate">
                  {app.name}
                </div>
                <div className="text-xs text-[var(--pc-text-muted)]">
                  Connected{" "}
                  {new Date(app.created * 1000).toLocaleDateString(undefined, {
                    year: "numeric",
                    month: "short",
                    day: "numeric",
                  })}
                </div>
              </div>
              <Button
                variant="secondary"
                size="sm"
                disabled={revokingId === app.id}
                onClick={() => void handleRevoke(app)}
              >
                Disconnect
              </Button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function MCPRedirectExceptionsCard() {
  const [revision, setRevision] = useState<number | undefined>(undefined);
  const [uris, setUris] = useState<string[] | null>(null);
  const [customInput, setCustomInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    api
      .readSettings()
      .then((res) => {
        if (!active) return;
        setRevision(res.settings.revision);
        setUris(res.settings.mcp_redirect_exceptions || []);
      })
      .catch(() => {
        if (active) setUris([]);
      });
    return () => {
      active = false;
    };
  }, []);

  const save = async (next: string[]) => {
    setBusy(true);
    setError("");
    try {
      const res = await api.updateMCPRedirectExceptions(next, revision);
      setRevision(res.settings.revision);
      setUris(res.settings.mcp_redirect_exceptions || []);
      toast({
        title: "Desktop client settings saved",
        description: "Changes apply to new OAuth connections right away.",
      });
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  };

  if (uris === null) return null;

  const cursorEnabled = uris.includes(CURSOR_CALLBACK_URI);
  const customUris = uris.filter((u) => u !== CURSOR_CALLBACK_URI);

  const toggleCursor = (checked: boolean) => {
    const next = checked
      ? [...uris.filter((u) => u !== CURSOR_CALLBACK_URI), CURSOR_CALLBACK_URI]
      : uris.filter((u) => u !== CURSOR_CALLBACK_URI);
    void save(next);
  };

  const addCustom = () => {
    const trimmed = customInput.trim();
    if (!trimmed) return;
    if (uris.includes(trimmed)) {
      setCustomInput("");
      return;
    }
    void save([...uris, trimmed]).then(() => setCustomInput(""));
  };

  const removeUri = (target: string) => {
    void save(uris.filter((u) => u !== target));
  };

  return (
    <section
      className="pc-card p-4 sm:p-6 space-y-4"
      aria-label="Native desktop clients"
    >
      <div>
        <h2 className="text-base font-semibold">Native desktop clients</h2>
        <p className="text-xs sm:text-sm text-[var(--pc-text-muted)] mt-0.5">
          Some desktop apps use a private callback URI instead of localhost or HTTPS. Enable only
          the clients you use.
        </p>
      </div>

      <div className="flex items-center justify-between gap-4 rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface-subtle)]/50 px-3.5 py-2.5">
        <div className="min-w-0">
          <div className="text-sm font-medium">Allow Cursor desktop</div>
          <div className="text-xs text-[var(--pc-text-muted)] font-mono break-all mt-0.5">
            {CURSOR_CALLBACK_URI}
          </div>
        </div>
        <Switch
          checked={cursorEnabled}
          disabled={busy}
          aria-label="Allow Cursor desktop"
          onCheckedChange={toggleCursor}
        />
      </div>

      <details className="space-y-3">
        <summary className="text-sm font-medium cursor-pointer text-[var(--pc-text)] select-none">
          Custom callback URIs
        </summary>
        <div className="pt-2 space-y-3">
          <div className="flex flex-wrap gap-2">
            <input
              type="text"
              value={customInput}
              disabled={busy}
              placeholder="client://host/oauth/callback"
              aria-label="Custom callback URI"
              onChange={(e) => setCustomInput(e.target.value)}
              className="pc-input flex-1 min-w-[220px] font-mono text-xs"
            />
            <Button
              variant="secondary"
              size="sm"
              disabled={busy || !customInput.trim()}
              onClick={addCustom}
            >
              <Plus size={14} />
              Add
            </Button>
          </div>
          {customUris.length > 0 && (
            <ul className="space-y-2">
              {customUris.map((uri) => (
                <li
                  key={uri}
                  className="flex items-center justify-between gap-2 rounded-lg border border-[var(--pc-border)] px-3 py-2 text-xs"
                >
                  <code className="font-mono break-all">{uri}</code>
                  <Button
                    variant="ghost"
                    size="icon"
                    disabled={busy}
                    aria-label={`Remove ${uri}`}
                    onClick={() => removeUri(uri)}
                  >
                    <Trash2 size={14} />
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </details>

      {error && (
        <p
          role="alert"
          className="text-sm rounded-lg px-3 py-2 bg-[var(--pc-danger-soft)] text-[var(--pc-danger)]"
        >
          {error}
        </p>
      )}
    </section>
  );
}

export function ConnectView({
  connection,
  onRetryConnection,
}: {
  connection: ConnectionState;
  onRetryConnection: () => void;
}) {
  return (
    <div className="max-w-3xl mx-auto space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Connect & MCP</h1>
        <p className="text-sm text-[var(--pc-text-muted)] mt-0.5">
          Connect AI agents to PocketContext Forms via Model Context Protocol (MCP) or local CLI.
        </p>
      </div>

      {connection.kind === "checking" && (
        <section className="pc-card p-6">
          <p role="status" className="text-sm text-[var(--pc-text-muted)]">
            Checking how this PocketContext Forms workspace is configured…
          </p>
        </section>
      )}

      {connection.kind === "unknown" && (
        <section className="pc-card p-6 space-y-3">
          <p role="alert" className="text-sm text-[var(--pc-danger)]">
            Could not check whether remote MCP is enabled on this server.
          </p>
          <Button variant="secondary" size="sm" onClick={onRetryConnection}>
            <RefreshCw size={14} />
            Retry
          </Button>
        </section>
      )}

      {connection.kind === "mcp" && (
        <>
          <CustomDomainCard
            subtitle="Serve public forms (/f/slug) on your own domain while Studio & MCP stay private on your Drop origin."
            originDescription="Drop workspace origin (Studio UI, owner sign-in, and MCP endpoint)."
            loadDomain={api.readCustomDomain}
          />

          <section className="pc-card p-4 sm:p-6 space-y-5">
            <div className="flex items-start gap-3">
              <div className="w-9 h-9 rounded-lg bg-[var(--pc-accent-soft)] text-[var(--pc-accent)] grid place-items-center shrink-0">
                <Plug size={18} />
              </div>
              <div className="min-w-0">
                <h2 className="text-base font-semibold">Remote MCP server</h2>
                <p className="text-xs sm:text-sm text-[var(--pc-text-muted)] mt-0.5">
                  Paste this URL wherever your AI platform or coding agent asks for a remote MCP
                  server (Claude, ChatGPT, Cursor, Antigravity, and other OAuth-capable clients).
                </p>
              </div>
            </div>

            <CopyBox value={connection.url} label="MCP URL" />

            <ol className="space-y-3 text-sm list-decimal list-inside text-[var(--pc-text)]">
              <li>
                <span className="font-medium">Add the MCP server URL</span> in your agent
                platform. Leave OAuth Client ID and Client Secret blank — dynamic client
                registration handles authentication automatically.
              </li>
              <li>
                <span className="font-medium">Approve access in this browser</span> when your
                platform opens the authorization page, using your owner account.
              </li>
              <li>
                <span className="font-medium">Start working with your forms</span> — ask your
                agent to draft a form, customize its theme, publish it, or analyze responses.
              </li>
            </ol>

            <div className="pt-4 border-t border-[var(--pc-border)] space-y-2.5">
              <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-[var(--pc-text-muted)]">
                <ShieldCheck size={14} />
                Available MCP tools
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                {MCP_TOOLS.map((tool) => (
                  <div
                    key={tool.name}
                    className="rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface-subtle)]/50 px-3 py-2"
                  >
                    <code className="text-xs font-semibold text-[var(--pc-accent)]">
                      {tool.name}
                    </code>
                    <p className="text-xs text-[var(--pc-text-muted)] mt-0.5">
                      {tool.desc}
                    </p>
                  </div>
                ))}
              </div>
            </div>
          </section>

          <ConnectedAppsCard />
          <MCPRedirectExceptionsCard />
        </>
      )}

      {connection.kind === "local" && (
        <>
          <section className="pc-card p-4 sm:p-6 space-y-5">
            <div className="flex items-start gap-3">
              <div className="w-9 h-9 rounded-lg bg-[var(--pc-accent-soft)] text-[var(--pc-accent)] grid place-items-center shrink-0">
                <Terminal size={18} />
              </div>
              <div className="min-w-0">
                <h2 className="text-base font-semibold">
                  Connect a local coding agent (CLI & skill)
                </h2>
                <p className="text-xs sm:text-sm text-[var(--pc-text-muted)] mt-0.5">
                  This workspace is running locally without a public HTTPS MCP domain. Install the
                  built-in skill once in your project folder to connect Claude Code, Codex, or
                  Antigravity.
                </p>
              </div>
            </div>

            <CopyBox value={SKILL_COMMAND} label="Skill command" />

            <ol className="space-y-2.5 text-sm list-decimal list-inside text-[var(--pc-text)]">
              <li>
                Run <code>{SKILL_COMMAND}</code> in your Forms project folder (on Windows, use{" "}
                <code>pocketcontext-forms.exe</code>).
              </li>
              <li>
                Ask your coding agent to inspect forms, create or publish conversational forms, or
                query responses with read-only SQL.
              </li>
            </ol>

            <details className="pt-2 border-t border-[var(--pc-border)] space-y-2">
              <summary className="text-sm font-medium cursor-pointer select-none">
                Use from another computer via private tunnel
              </summary>
              <p className="text-xs sm:text-sm text-[var(--pc-text-muted)] pt-2">
                Keep the tunnel running on the host computer, then generate an invitation for the
                other computer:
              </p>
              <div className="space-y-2">
                <CopyBox
                  value="./pocketcontext-forms tunnel serve --db ./forms.db"
                  label="Tunnel serve command"
                />
                <CopyBox
                  value="./pocketcontext-forms tunnel invite --db ./forms.db"
                  label="Tunnel invite command"
                />
              </div>
            </details>
          </section>

          <section className="pc-card p-4 sm:p-6 space-y-3">
            <h2 className="text-base font-semibold">Enable remote MCP</h2>
            <p className="text-xs sm:text-sm text-[var(--pc-text-muted)]">
              Cloud assistants (Claude, ChatGPT, Cursor, Antigravity remote MCP) require an HTTPS
              domain with <code>--mcp</code> enabled, or hosting on PocketContext Drop where MCP is
              configured automatically.
            </p>
            <CopyBox
              value="./pocketcontext-forms serve --headless --domain forms.example.com --mcp --db ./forms.db"
              label="HTTPS MCP command"
            />
          </section>
        </>
      )}

      <section className="pc-card p-4 sm:p-6 space-y-2">
        <h2 className="text-sm font-semibold">PocketContext & PocketBase APIs</h2>
        <p className="text-xs text-[var(--pc-text-muted)] leading-relaxed">
          Forms runs on embedded PocketBase with authenticated owner/agent routes (
          <code>/api/forms/read</code>, <code>/api/forms/write</code>,{" "}
          <code>/api/forms/agent-write</code>), read-only SQL and full-text search (
          <code>/api/context/schema</code>, <code>/api/context/query</code>,{" "}
          <code>/api/context/search</code>), and realtime subscriptions (<code>/api/realtime</code>
          ). Generic PocketBase collection REST routes stay closed on the public origin so every
          write is validated, revision-checked, and logged in <code>form_events</code>.
        </p>
      </section>
    </div>
  );
}
