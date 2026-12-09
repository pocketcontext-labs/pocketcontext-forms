import { useCallback, useEffect, useState } from "react";
import {
  FileText,
  HardDriveDownload,
  Home,
  Inbox,
  LogOut,
  Menu,
  Moon,
  Plug,
  Plus,
  Sun,
  X,
} from "lucide-react";
import { api, pb, type ConnectionState } from "./api";
import Brand from "./Brand";
import SignIn from "./SignIn";
import { AppToastRegion, Button, toast } from "./components/ui/primitives";
import type { DashboardSummary, FormRecord } from "./forms/types";
import { HomeView } from "./features/HomeView";
import { FormWorkspace } from "./features/FormWorkspace";
import { BackupsDialog } from "./features/BackupsDialog";
import { ConnectView } from "./features/ConnectView";
import { AllResponsesView } from "./features/AllResponsesView";
import {
  browserNavigation,
  isDropCallbackHash,
  isSigninHash,
  oauthTargetFromHash,
  takeDropReturn,
} from "./oauthReturn";
import {
  parseRoute,
  routeToHash,
  type AppRoute,
  type FormTab,
} from "./routes";

const COLOR_SCHEME_KEY = "pocketcontext.forms.color-scheme";

function getInitialScheme(): "light" | "dark" {
  if (typeof window === "undefined") return "light";
  const saved = window.localStorage.getItem(COLOR_SCHEME_KEY);
  if (saved === "dark" || saved === "light") return saved;
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches
    ? "dark"
    : "light";
}

function currentHash(): string {
  return typeof window === "undefined" ? "" : window.location.hash;
}

export default function App() {
  const [signedIn, setSignedIn] = useState(pb.authStore.isValid);
  const [hash, setHash] = useState<string>(currentHash);
  const [scheme, setScheme] = useState<"light" | "dark">(getInitialScheme);
  const [summary, setSummary] = useState<DashboardSummary>({
    forms_count: 0,
    published_count: 0,
    started_count: 0,
    completed_count: 0,
    unfinished_count: 0,
    completion_rate: 0,
  });
  const [forms, setForms] = useState<FormRecord[]>([]);
  const [customDomain, setCustomDomain] = useState<string>("");
  const [connection, setConnection] = useState<ConnectionState>({
    kind: "checking",
  });
  const [creating, setCreating] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [backupsOpen, setBackupsOpen] = useState(false);

  const signinHash = isSigninHash(hash) ? hash : "";
  const oauthTarget = signinHash ? oauthTargetFromHash(signinHash) : null;
  const route = parseRoute(hash);
  const activeFormId = route.kind === "form" ? route.formId : null;
  const activeFormTab: FormTab = route.kind === "form" ? route.tab : "build";

  const navigate = useCallback((next: AppRoute, options?: { replace?: boolean }) => {
    const nextHash = routeToHash(next);
    setDrawerOpen(false);
    if (window.location.hash !== nextHash) {
      const nextUrl = window.location.pathname + window.location.search + nextHash;
      if (options?.replace) {
        window.history.replaceState(null, "", nextUrl);
      } else {
        window.history.pushState(null, "", nextUrl);
      }
    }
    setHash(nextHash);
  }, []);

  useEffect(() => {
    const syncHash = () => setHash(window.location.hash);
    window.addEventListener("popstate", syncHash);
    window.addEventListener("hashchange", syncHash);
    return () => {
      window.removeEventListener("popstate", syncHash);
      window.removeEventListener("hashchange", syncHash);
    };
  }, []);

  // Strip stale Drop SSO callback fragments (#code=...&state=...) when already signed in.
  useEffect(() => {
    if (!signedIn || !isDropCallbackHash(hash)) return;
    const restoredHash = takeDropReturn() || "#/";
    window.history.replaceState(
      null,
      "",
      window.location.pathname + window.location.search + restoredHash,
    );
    setHash(restoredHash);
  }, [signedIn, hash]);

  // Drop invalid #/signin hashes that do not carry a safe same-origin OAuth target.
  useEffect(() => {
    if (!signinHash || oauthTarget) return;
    window.history.replaceState(
      null,
      "",
      window.location.pathname + window.location.search,
    );
    setHash("");
  }, [signinHash, oauthTarget]);

  // Complete same-tab OAuth consent return after verifying the owner session.
  useEffect(() => {
    if (!oauthTarget || !signedIn) return;
    let active = true;
    void api
      .refreshSession()
      .then(() => {
        if (active) browserNavigation.replace(oauthTarget);
      })
      .catch(() => {
        // refreshSession clears invalid tokens and returns to SignIn automatically.
      });
    return () => {
      active = false;
    };
  }, [oauthTarget, signedIn]);

  useEffect(() => {
    document.documentElement.dataset.colorScheme = scheme;
    try {
      window.localStorage.setItem(COLOR_SCHEME_KEY, scheme);
    } catch {
      // ignore private storage restrictions
    }
  }, [scheme]);

  useEffect(() => {
    const unsub = pb.authStore.onChange(() => {
      setSignedIn(pb.authStore.isValid);
    });
    if (pb.authStore.isValid && !oauthTarget) {
      void api.refreshSession().catch(() => {});
    }
    return () => unsub();
  }, [oauthTarget]);

  const loadConnection = useCallback(async () => {
    setConnection({ kind: "checking" });
    try {
      const info = await api.connection();
      setConnection(info);
    } catch {
      setConnection({ kind: "unknown" });
    }
  }, []);

  const loadDashboard = useCallback(async () => {
    if (!pb.authStore.isValid) return;
    try {
      const res = await api.readDashboard(false);
      setSummary(res.summary);
      setForms(res.forms);
      setCustomDomain(res.custom_domain || "");
    } catch (e) {
      toast({ title: "Could not load forms", description: String(e) });
    }
  }, []);

  useEffect(() => {
    if (signedIn && !oauthTarget) {
      void loadDashboard();
      void loadConnection();
    } else if (!signedIn) {
      setForms([]);
    }
  }, [signedIn, oauthTarget, loadDashboard, loadConnection]);

  useEffect(() => {
    if (signedIn && !oauthTarget && route.kind === "home") {
      void loadDashboard();
    }
  }, [signedIn, oauthTarget, route.kind, loadDashboard]);

  const navigateHome = () => navigate({ kind: "home" });
  const navigateResponses = () => navigate({ kind: "responses" });
  const navigateConnect = () => navigate({ kind: "connect" });
  const navigateForm = (formId: string, tab: FormTab = "build") =>
    navigate({ kind: "form", formId, tab });

  const handleCreateForm = async () => {
    setCreating(true);
    try {
      const res = await api.writeOp<{ form: FormRecord }>("form.create", {
        title: "Untitled form",
      });
      await loadDashboard();
      navigateForm(res.form.id);
    } catch (e) {
      toast({ title: "Could not create form", description: String(e) });
    } finally {
      setCreating(false);
    }
  };

  if (!signedIn) {
    return (
      <>
        <SignIn
          oauthReturn={Boolean(oauthTarget)}
          onHashRestored={(restored) => {
            setHash(restored);
          }}
        />
        <AppToastRegion />
      </>
    );
  }

  if (oauthTarget) {
    return (
      <main className="min-h-dvh grid place-items-center p-6 bg-[var(--pc-bg)] text-[var(--pc-text)]">
        <section className="pc-card w-full max-w-[410px] p-7 space-y-4">
          <Brand />
          <p role="status" className="text-sm text-[var(--pc-text-muted)]">
            Returning to the connection request…
          </p>
        </section>
      </main>
    );
  }

  const sidebarContent = (
    <div className="flex flex-col h-full">
      <div className="p-4 flex items-center justify-between border-b border-[var(--pc-border)]">
        <button
          type="button"
          onClick={navigateHome}
          aria-label="PocketContext Forms home"
          className="text-left bg-transparent border-0 p-0 cursor-pointer rounded-lg hover:opacity-85 transition-opacity focus-visible:outline-2 focus-visible:outline-[var(--pc-accent)] focus-visible:outline-offset-2"
        >
          <Brand />
        </button>
        <button
          type="button"
          className="md:hidden pc-btn pc-btn--ghost pc-btn--icon"
          aria-label="Close navigation"
          onClick={() => setDrawerOpen(false)}
        >
          <X size={16} />
        </button>
      </div>

      <div className="p-3 space-y-1.5">
        <Button
          variant="primary"
          className="w-full"
          disabled={creating}
          onClick={() => void handleCreateForm()}
        >
          <Plus size={16} />
          New form
        </Button>
        <button
          type="button"
          onClick={navigateHome}
          className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm font-medium border-0 cursor-pointer transition-colors ${
            route.kind === "home"
              ? "bg-[var(--pc-accent-soft)] text-[var(--pc-accent)]"
              : "bg-transparent text-[var(--pc-text-muted)] hover:bg-[var(--pc-surface-subtle)] hover:text-[var(--pc-text)]"
          }`}
        >
          <Home size={16} />
          Home
        </button>
        <button
          type="button"
          onClick={navigateResponses}
          className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm font-medium border-0 cursor-pointer transition-colors ${
            route.kind === "responses"
              ? "bg-[var(--pc-accent-soft)] text-[var(--pc-accent)]"
              : "bg-transparent text-[var(--pc-text-muted)] hover:bg-[var(--pc-surface-subtle)] hover:text-[var(--pc-text)]"
          }`}
        >
          <Inbox size={16} />
          <span className="flex-1 text-left">Responses</span>
        </button>
        <button
          type="button"
          onClick={navigateConnect}
          className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm font-medium border-0 cursor-pointer transition-colors ${
            route.kind === "connect"
              ? "bg-[var(--pc-accent-soft)] text-[var(--pc-accent)]"
              : "bg-transparent text-[var(--pc-text-muted)] hover:bg-[var(--pc-surface-subtle)] hover:text-[var(--pc-text)]"
          }`}
        >
          <Plug size={16} />
          <span className="flex-1 text-left">Connect & MCP</span>
        </button>
      </div>

      <div className="flex-1 overflow-y-auto px-3 py-2">
        <div className="px-2 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-[var(--pc-text-muted)]">
          Your forms
        </div>
        {forms.length === 0 ? (
          <p className="px-2 text-xs text-[var(--pc-text-muted)]">No forms yet</p>
        ) : (
          <ul className="space-y-0.5">
            {forms.map((f) => (
              <li key={f.id}>
                <button
                  type="button"
                  onClick={() => navigateForm(f.id)}
                  className={`w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-sm text-left border-0 cursor-pointer transition-colors ${
                    activeFormId === f.id
                      ? "bg-[var(--pc-accent-soft)] text-[var(--pc-accent)] font-medium"
                      : "bg-transparent text-[var(--pc-text)] hover:bg-[var(--pc-surface-subtle)]"
                  }`}
                >
                  <FileText size={14} className="shrink-0 opacity-70" />
                  <span className="truncate flex-1">{f.title}</span>
                  {f.status === "draft" && (
                    <span className="text-[10px] font-medium uppercase tracking-wide text-[var(--pc-text-muted)] shrink-0">
                      Draft
                    </span>
                  )}
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="p-3 border-t border-[var(--pc-border)] flex items-center justify-between gap-1">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => setBackupsOpen(true)}
          title="Backups"
        >
          <HardDriveDownload size={15} />
          Backups
        </Button>
        <div className="flex items-center gap-1">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Toggle color theme"
            onClick={() => setScheme((s) => (s === "light" ? "dark" : "light"))}
          >
            {scheme === "light" ? <Moon size={15} /> : <Sun size={15} />}
          </Button>
          <Button
            variant="ghost"
            size="icon"
            aria-label="Sign out"
            onClick={() => api.logout()}
          >
            <LogOut size={15} />
          </Button>
        </div>
      </div>
    </div>
  );

  return (
    <div className="min-h-dvh flex bg-[var(--pc-bg)] text-[var(--pc-text)]">
      {/* Desktop sidebar */}
      <aside className="hidden md:block w-[248px] shrink-0 border-r border-[var(--pc-border)] bg-[var(--pc-surface)] sticky top-0 h-dvh">
        {sidebarContent}
      </aside>

      {/* Mobile drawer */}
      {drawerOpen && (
        <div className="md:hidden fixed inset-0 z-50 flex">
          <div
            className="fixed inset-0 bg-black/40"
            onClick={() => setDrawerOpen(false)}
          />
          <aside className="relative z-10 w-[264px] bg-[var(--pc-surface)] h-full shadow-xl">
            {sidebarContent}
          </aside>
        </div>
      )}

      {/* Main area */}
      <div className="flex-1 min-w-0 flex flex-col">
        <header className="md:hidden flex items-center justify-between px-4 py-3 border-b border-[var(--pc-border)] bg-[var(--pc-surface)]">
          <button
            type="button"
            className="pc-btn pc-btn--ghost pc-btn--icon"
            aria-label="Open menu"
            onClick={() => setDrawerOpen(true)}
          >
            <Menu size={18} />
          </button>
          <button
            type="button"
            onClick={navigateHome}
            aria-label="PocketContext Forms home"
            className="text-left bg-transparent border-0 p-0 cursor-pointer rounded-lg hover:opacity-85 transition-opacity focus-visible:outline-2 focus-visible:outline-[var(--pc-accent)] focus-visible:outline-offset-2"
          >
            <Brand />
          </button>
          <div className="w-8" />
        </header>

        <main className="flex-1 p-4 sm:p-6 md:p-8 min-w-0">
          {activeFormId ? (
            <FormWorkspace
              formId={activeFormId}
              customDomain={customDomain}
              tab={activeFormTab}
              onTabChange={(nextTab) => navigateForm(activeFormId, nextTab)}
              onBack={navigateHome}
              onArchived={() => navigate({ kind: "home" }, { replace: true })}
              onFormUpdated={() => void loadDashboard()}
            />
          ) : route.kind === "responses" ? (
            <AllResponsesView
              forms={forms}
              onOpenForm={(id) => navigateForm(id, "responses")}
              onChanged={() => void loadDashboard()}
            />
          ) : route.kind === "connect" ? (
            <ConnectView
              connection={connection}
              onRetryConnection={() => void loadConnection()}
            />
          ) : (
            <HomeView
              summary={summary}
              forms={forms}
              creating={creating}
              onCreate={() => void handleCreateForm()}
              onOpen={(id) => navigateForm(id)}
              onOpenResponses={navigateResponses}
            />
          )}
        </main>
      </div>

      <BackupsDialog open={backupsOpen} onOpenChange={setBackupsOpen} />
      <AppToastRegion />
    </div>
  );
}
