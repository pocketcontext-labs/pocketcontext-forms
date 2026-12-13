import { ArrowUpRight, ChevronRight, FileText, Plus } from "lucide-react";
import type { DashboardSummary, FormRecord } from "../forms/types";
import { Button } from "../components/ui/primitives";

export function HomeView({
  summary,
  forms,
  creating,
  onCreate,
  onOpen,
  onOpenResponses,
}: {
  summary: DashboardSummary;
  forms: FormRecord[];
  creating: boolean;
  onCreate: () => void;
  onOpen: (formId: string) => void;
  onOpenResponses: () => void;
}) {
  return (
    <div className="max-w-5xl mx-auto space-y-6">
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Forms</h1>
          <p className="text-sm text-[var(--pc-text-muted)] mt-0.5">
            Create forms, publish links, and inspect responses.
          </p>
        </div>
        <Button variant="primary" disabled={creating} onClick={onCreate}>
          <Plus size={16} />
          New form
        </Button>
      </div>

      {/* 3 summary stat cards */}
      <div className="grid grid-cols-3 gap-2.5 sm:gap-4">
        <div className="pc-card p-3.5 sm:p-5">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Forms
          </div>
          <div className="text-2xl sm:text-3xl font-semibold mt-1 sm:mt-1.5 tabular-nums">
            {summary.forms_count}
          </div>
          <div className="text-[11px] sm:text-xs text-[var(--pc-text-muted)] mt-1">
            {summary.published_count} published
          </div>
        </div>

        <button
          type="button"
          onClick={onOpenResponses}
          className="pc-card p-3.5 sm:p-5 text-left cursor-pointer transition-colors hover:border-[var(--pc-accent)] hover:bg-[var(--pc-surface-subtle)]/50 focus-visible:outline-2 focus-visible:outline-[var(--pc-accent)] focus-visible:outline-offset-2 group"
        >
          <div className="flex items-center justify-between gap-1 text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            <span>Responses</span>
            <ArrowUpRight
              size={14}
              className="opacity-60 group-hover:opacity-100 group-hover:text-[var(--pc-accent)] transition-opacity shrink-0"
            />
          </div>
          <div className="text-2xl sm:text-3xl font-semibold mt-1 sm:mt-1.5 tabular-nums text-[var(--pc-text)]">
            {summary.completed_count}
          </div>
          <div className="text-[11px] sm:text-xs text-[var(--pc-text-muted)] mt-1">
            {summary.unfinished_count} unfinished
          </div>
        </button>

        <div className="pc-card p-3.5 sm:p-5">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Completion
          </div>
          <div className="text-2xl sm:text-3xl font-semibold mt-1 sm:mt-1.5 tabular-nums">
            {summary.completion_rate}%
          </div>
          <div className="text-[11px] sm:text-xs text-[var(--pc-text-muted)] mt-1">
            {summary.started_count} started
          </div>
        </div>
      </div>

      {forms.length === 0 ? (
        <div className="pc-card p-12 text-center space-y-3">
          <div className="mx-auto w-11 h-11 rounded-xl bg-[var(--pc-accent-soft)] text-[var(--pc-accent)] grid place-items-center">
            <FileText size={22} />
          </div>
          <h2 className="text-lg font-semibold">Create your first form</h2>
          <p className="text-sm text-[var(--pc-text-muted)] max-w-md mx-auto">
            Start with a clean conversational template, pick a theme, and share a
            direct link or embed it anywhere.
          </p>
          <div className="pt-2">
            <Button variant="primary" disabled={creating} onClick={onCreate}>
              <Plus size={16} />
              New form
            </Button>
          </div>
        </div>
      ) : (
        <div className="pc-card overflow-hidden">
          {/* Mobile card list */}
          <div className="sm:hidden divide-y divide-[var(--pc-border)]">
            {forms.map((f) => {
              const count = f.completed_count ?? 0;
              return (
                <button
                  key={f.id}
                  type="button"
                  onClick={() => onOpen(f.id)}
                  className="w-full text-left p-4 bg-transparent border-0 cursor-pointer hover:bg-[var(--pc-surface-subtle)]/60 active:bg-[var(--pc-surface-subtle)] transition-colors space-y-2"
                >
                  <div className="flex items-start justify-between gap-2.5">
                    <div className="min-w-0">
                      <div className="font-medium text-sm text-[var(--pc-text)] truncate">
                        {f.title}
                      </div>
                      <div className="text-xs text-[var(--pc-text-muted)] font-mono truncate mt-0.5">
                        /f/{f.slug}
                      </div>
                    </div>
                    <span className={`pc-chip pc-chip--${f.status} shrink-0`}>
                      {f.status === "published"
                        ? "Published"
                        : f.status === "archived"
                          ? "Archived"
                          : "Draft"}
                    </span>
                  </div>
                  <div className="flex items-center justify-between gap-2 text-xs text-[var(--pc-text-muted)]">
                    <span className="tabular-nums">
                      {count} {count === 1 ? "response" : "responses"} · {f.completion_rate ?? 0}%
                    </span>
                    <span className="inline-flex items-center gap-1 shrink-0 tabular-nums">
                      {formatShortDate(f.updated)}
                      <ChevronRight size={14} className="opacity-60" />
                    </span>
                  </div>
                </button>
              );
            })}
          </div>

          {/* Desktop table */}
          <div className="hidden sm:block overflow-x-auto">
            <table className="w-full text-left border-collapse text-sm">
              <thead>
                <tr className="border-b border-[var(--pc-border)] text-xs uppercase tracking-wider text-[var(--pc-text-muted)] bg-[var(--pc-surface-subtle)]">
                  <th className="py-3 px-4 font-medium">Title</th>
                  <th className="py-3 px-4 font-medium">Status</th>
                  <th className="py-3 px-4 font-medium text-right">Responses</th>
                  <th className="py-3 px-4 font-medium text-right">Completion</th>
                  <th className="py-3 px-4 font-medium">Updated</th>
                  <th className="py-3 px-4 font-medium text-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {forms.map((f) => (
                  <tr
                    key={f.id}
                    className="border-b last:border-b-0 border-[var(--pc-border)] hover:bg-[var(--pc-surface-subtle)]/60 transition-colors"
                  >
                    <td className="py-3 px-4">
                      <button
                        type="button"
                        onClick={() => onOpen(f.id)}
                        className="font-medium text-[var(--pc-text)] hover:text-[var(--pc-accent)] text-left bg-transparent border-0 p-0 cursor-pointer"
                      >
                        {f.title}
                      </button>
                      <div className="text-xs text-[var(--pc-text-muted)] font-mono">
                        /f/{f.slug}
                      </div>
                    </td>
                    <td className="py-3 px-4">
                      <span className={`pc-chip pc-chip--${f.status}`}>
                        {f.status === "published" ? "Published" : f.status === "archived" ? "Archived" : "Draft"}
                      </span>
                    </td>
                    <td className="py-3 px-4 text-right tabular-nums">
                      {f.completed_count ?? 0}
                    </td>
                    <td className="py-3 px-4 text-right tabular-nums">
                      {f.completion_rate ?? 0}%
                    </td>
                    <td className="py-3 px-4 text-xs text-[var(--pc-text-muted)] whitespace-nowrap">
                      {formatShortDate(f.updated)}
                    </td>
                    <td className="py-3 px-4 text-right">
                      <Button size="sm" variant="secondary" onClick={() => onOpen(f.id)}>
                        Open
                        <ArrowUpRight size={14} />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
}

function formatShortDate(iso: string): string {
  if (!iso) return "—";
  const d = new Date(iso.replace(" ", "T"));
  if (Number.isNaN(d.getTime())) return iso.slice(0, 10);
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" });
}
