import { useCallback, useEffect, useState } from "react";
import {
  FileText,
  HardDriveDownload,
  Home,
  LogOut,
  Menu,
  Moon,
  Plus,
  Sun,
  X,
} from "lucide-react";
import { api, pb } from "./api";
import Brand from "./Brand";
import SignIn from "./SignIn";
import { AppToastRegion, Button, toast } from "./components/ui/primitives";
import type { DashboardSummary, FormRecord } from "./forms/types";
import { HomeView } from "./features/HomeView";
import { FormWorkspace } from "./features/FormWorkspace";
import { BackupsDialog } from "./features/BackupsDialog";

const COLOR_SCHEME_KEY = "pocketcontext.forms.color-scheme";

function getInitialScheme(): "light" | "dark" {
  if (typeof window === "undefined") return "light";
  const saved = window.localStorage.getItem(COLOR_SCHEME_KEY);
  if (saved === "dark" || saved === "light") return saved;
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches
    ? "dark"
    : "light";
}

export default function App() {
  const [signedIn, setSignedIn] = useState(pb.authStore.isValid);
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
  const [activeFormId, setActiveFormId] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [backupsOpen, setBackupsOpen] = useState(false);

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
    if (pb.authStore.isValid) {
      void api.refreshSession().catch(() => {});
    }
    return () => unsub();
  }, []);

  const loadDashboard = useCallback(async () => {
    if (!pb.authStore.isValid) return;
    try {
      const res = await api.readDashboard(false);
      setSummary(res.summary);
      setForms(res.forms);
    } catch (e) {
      toast({ title: "Could not load forms", description: String(e) });
    }
  }, []);

  useEffect(() => {
    if (signedIn) {
      void loadDashboard();
    } else {
      setActiveFormId(null);
      setForms([]);
    }
  }, [signedIn, loadDashboard]);

  const handleCreateForm = async () => {
    setCreating(true);
    try {
      const res = await api.writeOp<{ form: FormRecord }>("form.create", {
        title: "Untitled form",
      });
      await loadDashboard();
      setActiveFormId(res.form.id);
      setDrawerOpen(false);
    } catch (e) {
      toast({ title: "Could not create form", description: String(e) });
    } finally {
      setCreating(false);
    }
  };

  if (!signedIn) {
    return (
      <>
        <SignIn />
        <AppToastRegion />
      </>
    );
  }

  const sidebarContent = (
    <div className="flex flex-col h-full">
      <div className="p-4 flex items-center justify-between border-b border-[var(--pc-border)]">
        <Brand />
        <button
          type="button"
          className="md:hidden pc-btn pc-btn--ghost pc-btn--icon"
          aria-label="Close navigation"
          onClick={() => setDrawerOpen(false)}
        >
          <X size={16} />
        </button>
      </div>

      <div className="p-3 space-y-2">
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
          onClick={() => {
            setActiveFormId(null);
            setDrawerOpen(false);
          }}
          className={`w-full flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm font-medium border-0 cursor-pointer transition-colors ${
            activeFormId === null
              ? "bg-[var(--pc-accent-soft)] text-[var(--pc-accent)]"
              : "bg-transparent text-[var(--pc-text-muted)] hover:bg-[var(--pc-surface-subtle)] hover:text-[var(--pc-text)]"
          }`}
        >
          <Home size={16} />
          Home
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
                  onClick={() => {
                    setActiveFormId(f.id);
                    setDrawerOpen(false);
                  }}
                  className={`w-full flex items-center gap-2 px-2.5 py-2 rounded-lg text-sm text-left border-0 cursor-pointer transition-colors ${
                    activeFormId === f.id
                      ? "bg-[var(--pc-accent-soft)] text-[var(--pc-accent)] font-medium"
                      : "bg-transparent text-[var(--pc-text)] hover:bg-[var(--pc-surface-subtle)]"
                  }`}
                >
                  <FileText size={14} className="shrink-0 opacity-70" />
                  <span className="truncate flex-1">{f.title}</span>
                  {f.status === "published" && (
                    <span
                      className="w-2 h-2 rounded-full bg-[var(--pc-accent)] shrink-0"
                      title="Published"
                    />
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
          <Brand />
          <div className="w-8" />
        </header>

        <main className="flex-1 p-4 sm:p-6 md:p-8 min-w-0">
          {activeFormId ? (
            <FormWorkspace
              formId={activeFormId}
              onBack={() => {
                setActiveFormId(null);
                void loadDashboard();
              }}
              onFormUpdated={() => void loadDashboard()}
            />
          ) : (
            <HomeView
              summary={summary}
              forms={forms}
              creating={creating}
              onCreate={() => void handleCreateForm()}
              onOpen={(id) => setActiveFormId(id)}
            />
          )}
        </main>
      </div>

      <BackupsDialog open={backupsOpen} onOpenChange={setBackupsOpen} />
      <AppToastRegion />
    </div>
  );
}
