import { useCallback, useEffect, useState } from "react";
import {
  Archive,
  ArrowUpRight,
  ChevronRight,
  Download,
  Inbox,
  Search,
  ShieldAlert,
  ShieldCheck,
  X,
} from "lucide-react";
import { api } from "../api";
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  Button,
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogContent,
  DialogTitle,
  SegmentedControl,
  SegmentedControlItem,
  toast,
} from "../components/ui/primitives";
import type { FormRecord, FormStats, ResponseRecord } from "../forms/types";
import { formatAnswerDisplay } from "../forms/types";

const PAGE_SIZE = 25;
type StatusFilter = "all" | "completed" | "started" | "spam";
type DateRangeFilter = "all" | "today" | "7d" | "30d";

function dateFromFilter(range: DateRangeFilter): string | undefined {
  if (range === "all") return undefined;
  const now = new Date();
  if (range === "7d") now.setDate(now.getDate() - 7);
  if (range === "30d") now.setDate(now.getDate() - 30);
  return now.toISOString().slice(0, 10);
}

function formatDateTime(iso: string): string {
  if (!iso) return "—";
  const d = new Date(iso.replace(" ", "T"));
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function answerPreview(resp: ResponseRecord): string {
  if (resp.fields && resp.fields.length > 0) {
    return resp.fields
      .slice(0, 3)
      .map((f) => formatAnswerDisplay(f.value))
      .filter((s) => s && s !== "—")
      .join(" · ");
  }
  const vals = Object.values(resp.answers || {})
    .slice(0, 3)
    .map((v) => formatAnswerDisplay(v))
    .filter((s) => s && s !== "—");
  return vals.join(" · ") || "No answers yet";
}

export function AllResponsesView({
  forms,
  onOpenForm,
  onChanged,
}: {
  forms: FormRecord[];
  onOpenForm: (formId: string) => void;
  onChanged: () => void;
}) {
  const [formId, setFormId] = useState<string>("");
  const [status, setStatus] = useState<StatusFilter>("all");
  const [dateRange, setDateRange] = useState<DateRangeFilter>("all");
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [loading, setLoading] = useState(true);
  const [responses, setResponses] = useState<ResponseRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [stats, setStats] = useState<FormStats>({
    started: 0,
    completed: 0,
    unfinished: 0,
    completion_rate: 0,
  });
  const [detail, setDetail] = useState<ResponseRecord | null>(null);
  const [archivingId, setArchivingId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.readResponses({
        form_id: formId || undefined,
        status,
        search: search.trim() || undefined,
        from: dateFromFilter(dateRange),
        limit: PAGE_SIZE,
        offset,
      });
      setResponses(res.responses);
      setTotal(res.total);
      setStats(res.stats);
    } catch (e) {
      toast({ title: "Could not load responses", description: String(e) });
    } finally {
      setLoading(false);
    }
  }, [formId, status, dateRange, search, offset]);

  useEffect(() => {
    void load();
  }, [load]);

  const hasActiveFilters =
    formId !== "" || status !== "all" || dateRange !== "all" || search.trim() !== "";

  const clearFilters = () => {
    setFormId("");
    setStatus("all");
    setDateRange("all");
    setSearch("");
    setOffset(0);
  };

  const selectedForm = forms.find((f) => f.id === formId);

  const handleExportCSV = async () => {
    if (!selectedForm) return;
    try {
      const includeUnfinished = status !== "completed";
      const url = `/api/forms/export/${encodeURIComponent(selectedForm.id)}.csv${
        includeUnfinished ? "?unfinished=1" : ""
      }`;
      await api.downloadAuthenticated(url, `${selectedForm.slug}-responses.csv`);
      toast({ title: "CSV exported" });
    } catch (e) {
      toast({ title: "CSV export failed", description: String(e) });
    }
  };

  const handleToggleSpam = async (resp: ResponseRecord) => {
    try {
      const op = resp.status === "spam" ? "response.unmark_spam" : "response.mark_spam";
      await api.writeOp(op, { response_id: resp.id });
      setDetail(null);
      toast({ title: resp.status === "spam" ? "Restored from spam" : "Marked as spam" });
      onChanged();
      await load();
    } catch (e) {
      toast({ title: "Could not update response", description: String(e) });
    }
  };

  const handleArchiveResponse = async (id: string) => {
    try {
      await api.writeOp("response.archive", { response_id: id });
      setArchivingId(null);
      if (detail?.id === id) setDetail(null);
      toast({ title: "Response archived" });
      onChanged();
      await load();
    } catch (e) {
      toast({ title: "Could not archive response", description: String(e) });
    }
  };

  return (
    <div className="max-w-5xl mx-auto space-y-6">
      <div className="flex items-center justify-between gap-4 flex-wrap">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Responses</h1>
          <p className="text-sm text-[var(--pc-text-muted)] mt-0.5">
            Browse, search, and filter submissions across all your forms.
          </p>
        </div>
        {selectedForm && (
          <Button variant="secondary" size="sm" onClick={() => void handleExportCSV()}>
            <Download size={14} />
            Export CSV
          </Button>
        )}
      </div>

      {/* Summary strip */}
      <div className="grid grid-cols-3 gap-2.5 sm:gap-4">
        <div className="pc-card p-3.5 sm:p-4">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Completed
          </div>
          <div className="text-xl sm:text-2xl font-semibold mt-1 tabular-nums">
            {stats.completed}
          </div>
        </div>
        <div className="pc-card p-3.5 sm:p-4">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Unfinished
          </div>
          <div className="text-xl sm:text-2xl font-semibold mt-1 tabular-nums">
            {stats.unfinished}
          </div>
        </div>
        <div className="pc-card p-3.5 sm:p-4">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Completion
          </div>
          <div className="text-xl sm:text-2xl font-semibold mt-1 tabular-nums">
            {stats.completion_rate}%
          </div>
        </div>
      </div>

      {/* Filters */}
      <div className="pc-card p-3.5 sm:p-4 space-y-3">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-12 gap-2.5 items-center">
          <div className="relative lg:col-span-5">
            <Search
              size={15}
              className="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--pc-text-muted)] pointer-events-none"
            />
            <input
              type="search"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setOffset(0);
              }}
              placeholder="Search answers, email, or form…"
              aria-label="Search responses"
              className="pc-input !pl-9"
            />
          </div>

          <div className="lg:col-span-4">
            <select
              aria-label="Filter by form"
              value={formId}
              onChange={(e) => {
                setFormId(e.target.value);
                setOffset(0);
              }}
              className="pc-select"
            >
              <option value="">All forms ({forms.length})</option>
              {forms.map((f) => (
                <option key={f.id} value={f.id}>
                  {f.title}
                </option>
              ))}
            </select>
          </div>

          <div className="lg:col-span-3">
            <select
              aria-label="Filter by date"
              value={dateRange}
              onChange={(e) => {
                setDateRange(e.target.value as DateRangeFilter);
                setOffset(0);
              }}
              className="pc-select"
            >
              <option value="all">Any time</option>
              <option value="today">Today</option>
              <option value="7d">Last 7 days</option>
              <option value="30d">Last 30 days</option>
            </select>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2.5 pt-2 border-t border-[var(--pc-border)]">
          <SegmentedControl
            aria-label="Filter by status"
            value={status}
            onValueChange={(val) => {
              if (val === "all" || val === "completed" || val === "started" || val === "spam") {
                setStatus(val);
                setOffset(0);
              }
            }}
            className="pc-seg"
          >
            <SegmentedControlItem value="all" className="pc-seg-item">
              All
            </SegmentedControlItem>
            <SegmentedControlItem value="completed" className="pc-seg-item">
              Completed
            </SegmentedControlItem>
            <SegmentedControlItem value="started" className="pc-seg-item">
              Unfinished
            </SegmentedControlItem>
            <SegmentedControlItem value="spam" className="pc-seg-item">
              Spam{stats.spam ? ` (${stats.spam})` : ""}
            </SegmentedControlItem>
          </SegmentedControl>

          <div className="flex items-center gap-3 text-xs text-[var(--pc-text-muted)]">
            <span className="tabular-nums">
              {total} {total === 1 ? "result" : "results"}
            </span>
            {hasActiveFilters && (
              <Button variant="ghost" size="sm" onClick={clearFilters}>
                Clear filters
              </Button>
            )}
          </div>
        </div>
      </div>

      {/* Results table */}
      {loading ? (
        <div className="pc-card p-10 text-center text-sm text-[var(--pc-text-muted)]">
          Loading responses…
        </div>
      ) : responses.length === 0 ? (
        <div className="pc-card p-12 text-center space-y-2.5">
          <div className="mx-auto w-11 h-11 rounded-xl bg-[var(--pc-accent-soft)] text-[var(--pc-accent)] grid place-items-center">
            <Inbox size={20} />
          </div>
          <h2 className="text-base font-semibold">No matching responses</h2>
          <p className="text-sm text-[var(--pc-text-muted)] max-w-md mx-auto">
            {hasActiveFilters
              ? "Try clearing or adjusting your filters."
              : "Submissions from your published forms will appear here automatically."}
          </p>
          {hasActiveFilters && (
            <div className="pt-2">
              <Button variant="secondary" size="sm" onClick={clearFilters}>
                Clear filters
              </Button>
            </div>
          )}
        </div>
      ) : (
        <div className="pc-card overflow-hidden">
          {/* Mobile card list */}
          <div className="sm:hidden divide-y divide-[var(--pc-border)]">
            {responses.map((r) => {
              const preview = answerPreview(r);
              const emptyPreview = preview === "No answers yet";
              return (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => setDetail(r)}
                  className="w-full text-left p-4 bg-transparent border-0 cursor-pointer hover:bg-[var(--pc-surface-subtle)]/60 active:bg-[var(--pc-surface-subtle)] transition-colors space-y-1.5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium text-sm text-[var(--pc-text)] truncate min-w-0">
                      {r.form_title || "Untitled form"}
                    </span>
                    <span
                      className={`pc-chip shrink-0 ${
                        r.status === "completed" ? "pc-chip--published" : "pc-chip--draft"
                      }`}
                    >
                      {r.status === "completed" ? "Completed" : "Unfinished"}
                    </span>
                  </div>
                  <div
                    className={`text-sm line-clamp-2 break-words ${
                      emptyPreview ? "text-[var(--pc-text-muted)] italic" : "text-[var(--pc-text)]"
                    }`}
                  >
                    {preview}
                  </div>
                  <div className="flex items-center justify-between gap-2 text-xs text-[var(--pc-text-muted)] pt-0.5">
                    <span className="font-mono truncate min-w-0">
                      {r.form_slug ? `/f/${r.form_slug}` : ""}
                    </span>
                    <span className="inline-flex items-center gap-1 shrink-0 tabular-nums">
                      {formatDateTime(r.completed_at || r.started_at)}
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
                  <th className="py-3 px-4 font-medium">Form</th>
                  <th className="py-3 px-4 font-medium">Status</th>
                  <th className="py-3 px-4 font-medium">Answers</th>
                  <th className="py-3 px-4 font-medium whitespace-nowrap">Submitted</th>
                  <th className="py-3 px-4 font-medium text-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {responses.map((r) => (
                  <tr
                    key={r.id}
                    onClick={() => setDetail(r)}
                    className="border-b last:border-b-0 border-[var(--pc-border)] hover:bg-[var(--pc-surface-subtle)]/60 cursor-pointer transition-colors"
                  >
                    <td className="py-3 px-4 align-top">
                      <div className="font-medium text-[var(--pc-text)]">
                        {r.form_title || "Untitled form"}
                      </div>
                      {r.form_slug && (
                        <div className="text-xs text-[var(--pc-text-muted)] font-mono">
                          /f/{r.form_slug}
                        </div>
                      )}
                    </td>
                    <td className="py-3 px-4 align-top whitespace-nowrap">
                      <span
                        className={`pc-chip ${
                          r.status === "completed" ? "pc-chip--published" : "pc-chip--draft"
                        }`}
                      >
                        {r.status === "completed" ? "Completed" : "Unfinished"}
                      </span>
                    </td>
                    <td className="py-3 px-4 align-top max-w-[360px]">
                      <div className="text-sm text-[var(--pc-text)] line-clamp-2 break-words">
                        {answerPreview(r)}
                      </div>
                    </td>
                    <td className="py-3 px-4 align-top text-xs text-[var(--pc-text-muted)] whitespace-nowrap">
                      {formatDateTime(r.completed_at || r.started_at)}
                    </td>
                    <td
                      className="py-3 px-4 align-top text-right whitespace-nowrap"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => setDetail(r)}
                      >
                        View
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {total > PAGE_SIZE && (
            <div className="px-4 py-3 border-t border-[var(--pc-border)] flex items-center justify-between text-xs text-[var(--pc-text-muted)]">
              <span>
                Showing {offset + 1}–{Math.min(offset + PAGE_SIZE, total)} of {total}
              </span>
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={offset === 0}
                  onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                >
                  Previous
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={offset + PAGE_SIZE >= total}
                  onClick={() => setOffset(offset + PAGE_SIZE)}
                >
                  Next
                </Button>
              </div>
            </div>
          )}
        </div>
      )}

      {/* Response detail modal */}
      <Dialog open={detail !== null} onOpenChange={(open) => !open && setDetail(null)}>
        <DialogBackdrop className="pc-dialog-backdrop" />
        <DialogContent className="pc-dialog-content space-y-4">
          {detail && (
            <>
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <DialogTitle className="text-lg font-semibold truncate">
                      {detail.form_title || "Response details"}
                    </DialogTitle>
                    <span
                      className={`pc-chip ${
                        detail.status === "completed" ? "pc-chip--published" : "pc-chip--draft"
                      }`}
                    >
                      {detail.status === "spam"
                        ? `Spam${detail.spam_reason ? ` · ${detail.spam_reason}` : ""}`
                        : detail.status === "completed"
                          ? "Completed"
                          : "Unfinished"}
                    </span>
                  </div>
                  <p className="text-xs text-[var(--pc-text-muted)] mt-1">
                    {formatDateTime(detail.completed_at || detail.started_at)}
                  </p>
                </div>
                <DialogClose
                  className="pc-btn pc-btn--ghost pc-btn--icon"
                  aria-label="Close"
                >
                  <X size={16} />
                </DialogClose>
              </div>

              <div className="space-y-3 max-h-[55vh] overflow-y-auto pr-1">
                {detail.fields && detail.fields.length > 0 ? (
                  detail.fields.map((f) => (
                    <div
                      key={f.block_id}
                      className="rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface-subtle)]/40 p-3 space-y-1"
                    >
                      <div className="text-xs font-medium text-[var(--pc-text-muted)]">
                        {f.title}
                      </div>
                      <div className="text-sm text-[var(--pc-text)] whitespace-pre-wrap break-words">
                        {formatAnswerDisplay(f.value)}
                      </div>
                    </div>
                  ))
                ) : (
                  <p className="text-sm text-[var(--pc-text-muted)]">
                    No answers were submitted for this response.
                  </p>
                )}
              </div>

              <div className="flex flex-wrap items-center justify-between gap-2 pt-3 border-t border-[var(--pc-border)]">
                <div className="flex items-center gap-2">
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => void handleToggleSpam(detail)}
                  >
                    {detail.status === "spam" ? (
                      <>
                        <ShieldCheck size={14} />
                        Not spam
                      </>
                    ) : (
                      <>
                        <ShieldAlert size={14} />
                        Mark spam
                      </>
                    )}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => setArchivingId(detail.id)}
                  >
                    <Archive size={14} />
                    Archive
                  </Button>
                </div>
                <div className="flex items-center gap-2">
                  {detail.form_id && (
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        const fid = detail.form_id;
                        setDetail(null);
                        onOpenForm(fid);
                      }}
                    >
                      Open form
                      <ArrowUpRight size={14} />
                    </Button>
                  )}
                  <DialogClose className="pc-btn pc-btn--primary pc-btn--sm">
                    Done
                  </DialogClose>
                </div>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>

      {/* Archive confirmation */}
      <AlertDialog
        open={archivingId !== null}
        onOpenChange={(open) => !open && setArchivingId(null)}
      >
        <AlertDialogBackdrop className="pc-dialog-backdrop" />
        <AlertDialogContent className="pc-dialog-content space-y-4">
          <AlertDialogTitle className="text-lg font-semibold">
            Archive response?
          </AlertDialogTitle>
          <AlertDialogDescription className="text-sm text-[var(--pc-text-muted)]">
            This removes the response from your active list while preserving it in backups.
          </AlertDialogDescription>
          <div className="flex justify-end gap-2 pt-2">
            <AlertDialogClose className="pc-btn pc-btn--secondary">
              Cancel
            </AlertDialogClose>
            <Button
              variant="danger"
              onClick={() => archivingId && void handleArchiveResponse(archivingId)}
            >
              Archive response
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
