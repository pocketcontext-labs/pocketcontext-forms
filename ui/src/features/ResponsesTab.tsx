import { useCallback, useEffect, useState } from "react";
import { Archive, ChevronRight, Download, Search, ShieldAlert, ShieldCheck, X } from "lucide-react";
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
  Switch,
  toast,
} from "../components/ui/primitives";
import type { BlockRecord, FormRecord, FormStats, ResponseRecord } from "../forms/types";
import { formatAnswerDisplay, isQuestionBlock } from "../forms/types";

const PAGE_SIZE = 25;

export function ResponsesTab({
  form,
  blocks,
}: {
  form: FormRecord;
  blocks: BlockRecord[];
}) {
  const [includeUnfinished, setIncludeUnfinished] = useState(false);
  const [showSpam, setShowSpam] = useState(false);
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

  const questions = blocks.filter((b) => isQuestionBlock(b.type));

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.readResponses({
        form_id: form.id,
        status: showSpam ? "spam" : undefined,
        include_unfinished: showSpam ? false : includeUnfinished,
        search: search.trim() || undefined,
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
  }, [form.id, includeUnfinished, showSpam, search, offset]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleExportCSV = async () => {
    try {
      const url = `/api/forms/export/${encodeURIComponent(form.id)}.csv${
        includeUnfinished ? "?unfinished=1" : ""
      }`;
      await api.downloadAuthenticated(url, `${form.slug}-responses.csv`);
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
      await load();
    } catch (e) {
      toast({ title: "Could not archive response", description: String(e) });
    }
  };

  return (
    <>
      <div className="space-y-5">
      {/* 3 stat cards + drop-off insight */}
      <div className="grid grid-cols-3 gap-2.5 sm:gap-4">
        <div className="pc-card p-3.5 sm:p-5">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Started
          </div>
          <div className="text-2xl sm:text-3xl font-semibold mt-1 sm:mt-1.5 tabular-nums">
            {stats.started}
          </div>
        </div>
        <div className="pc-card p-3.5 sm:p-5">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Completed
          </div>
          <div className="text-2xl sm:text-3xl font-semibold mt-1 sm:mt-1.5 tabular-nums">
            {stats.completed}
          </div>
        </div>
        <div className="pc-card p-3.5 sm:p-5">
          <div className="text-[11px] sm:text-xs font-medium uppercase tracking-wider text-[var(--pc-text-muted)]">
            Completion
          </div>
          <div className="text-2xl sm:text-3xl font-semibold mt-1 sm:mt-1.5 tabular-nums">
            {stats.completion_rate}%
          </div>
          {stats.top_dropoff_block_title && (stats.top_dropoff_count ?? 0) > 0 && (
            <div className="text-xs text-[var(--pc-text-muted)] mt-1 truncate">
              Most drop off at “{stats.top_dropoff_block_title}”
            </div>
          )}
        </div>
      </div>

      {/* Controls */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div className="relative w-full sm:w-64">
          <Search
            size={15}
            className="absolute left-3 top-1/2 -translate-y-1/2 text-[var(--pc-text-muted)] pointer-events-none"
          />
          <input
            type="search"
            placeholder="Filter answers…"
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setOffset(0);
            }}
            className="pc-input pl-9"
          />
        </div>

        <div className="flex items-center justify-between sm:justify-end gap-3 flex-wrap">
          {!showSpam && (
            <label className="inline-flex items-center gap-2.5 text-sm cursor-pointer">
              <Switch
                checked={includeUnfinished}
                aria-label="Include unfinished responses"
                onCheckedChange={(checked) => {
                  setIncludeUnfinished(checked);
                  setOffset(0);
                }}
              />
              <span className="text-sm text-[var(--pc-text-muted)]">
                Include unfinished
              </span>
            </label>
          )}

          <Button
            variant={showSpam ? "primary" : "secondary"}
            size="sm"
            onClick={() => {
              setShowSpam((v) => !v);
              setOffset(0);
            }}
          >
            <ShieldAlert size={14} />
            Spam{stats.spam ? ` (${stats.spam})` : ""}
          </Button>

          <Button
            variant="secondary"
            size="sm"
            disabled={total === 0 || showSpam}
            onClick={() => void handleExportCSV()}
          >
            <Download size={14} />
            Export CSV
          </Button>
        </div>
      </div>

      {/* Responses Table */}
      <div className="pc-card overflow-hidden">
        {loading ? (
          <div className="p-10 text-center text-sm text-[var(--pc-text-muted)]">
            Loading responses…
          </div>
        ) : responses.length === 0 ? (
          <div className="p-12 text-center text-sm text-[var(--pc-text-muted)]">
            No responses yet.
          </div>
        ) : (
          <>
            {/* Mobile card list */}
            <div className="sm:hidden divide-y divide-[var(--pc-border)]">
              {responses.map((r) => {
                const answered = questions
                  .map((q) => ({
                    id: q.id,
                    title: q.title || q.type,
                    value: formatAnswerDisplay(r.answers[q.id]),
                  }))
                  .filter((item) => item.value && item.value !== "—")
                  .slice(0, 2);
                return (
                  <button
                    key={r.id}
                    type="button"
                    onClick={() => setDetail(r)}
                    className="w-full text-left p-4 bg-transparent border-0 cursor-pointer hover:bg-[var(--pc-surface-subtle)]/60 active:bg-[var(--pc-surface-subtle)] transition-colors space-y-2"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs text-[var(--pc-text-muted)] tabular-nums">
                        {formatDateTime(r.completed_at || r.started_at)}
                      </span>
                      <span className="inline-flex items-center gap-1.5 shrink-0">
                        <span
                          className={`pc-chip ${
                            r.status === "completed"
                              ? "pc-chip--published"
                              : "pc-chip--draft"
                          }`}
                        >
                          {r.status === "spam"
                            ? `Spam${r.spam_reason ? ` · ${r.spam_reason}` : ""}`
                            : r.status === "completed"
                              ? "Completed"
                              : "Unfinished"}
                        </span>
                        <ChevronRight size={14} className="text-[var(--pc-text-muted)] opacity-60" />
                      </span>
                    </div>
                    {answered.length > 0 ? (
                      <div className="text-sm text-[var(--pc-text)] line-clamp-2 break-words">
                        {answered.map((a) => a.value).join(" · ")}
                      </div>
                    ) : (
                      <div className="text-sm text-[var(--pc-text-muted)] italic">
                        No answers yet
                      </div>
                    )}
                  </button>
                );
              })}
            </div>

            {/* Desktop table */}
            <div className="hidden sm:block overflow-x-auto">
              <table className="w-full text-left border-collapse text-sm">
              <thead>
                <tr className="border-b border-[var(--pc-border)] text-xs uppercase tracking-wider text-[var(--pc-text-muted)] bg-[var(--pc-surface-subtle)]">
                  <th className="py-3 px-4 font-medium whitespace-nowrap">Date</th>
                  {questions.slice(0, 5).map((q) => (
                    <th key={q.id} className="py-3 px-4 font-medium max-w-[220px] truncate">
                      {q.title || q.type}
                    </th>
                  ))}
                  <th className="py-3 px-4 font-medium">Status</th>
                  <th className="py-3 px-4 font-medium text-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {responses.map((r) => (
                  <tr
                    key={r.id}
                    onClick={() => setDetail(r)}
                    className="border-b last:border-b-0 border-[var(--pc-border)] hover:bg-[var(--pc-surface-subtle)]/70 cursor-pointer"
                  >
                    <td className="py-3 px-4 text-xs text-[var(--pc-text-muted)] whitespace-nowrap">
                      {formatDateTime(r.completed_at || r.started_at)}
                    </td>
                    {questions.slice(0, 5).map((q) => {
                      const text = formatAnswerDisplay(r.answers[q.id]);
                      return (
                        <td
                          key={q.id}
                          title={text}
                          className="py-3 px-4 max-w-[240px] truncate"
                        >
                          {text}
                        </td>
                      );
                    })}
                    <td className="py-3 px-4">
                      <span
                        className={`pc-chip ${
                          r.status === "completed"
                            ? "pc-chip--published"
                            : "pc-chip--draft"
                        }`}
                      >
                        {r.status === "spam"
                          ? `Spam${r.spam_reason ? ` · ${r.spam_reason}` : ""}`
                          : r.status === "completed"
                            ? "Completed"
                            : "Unfinished"}
                      </span>
                    </td>
                    <td
                      className="py-3 px-4 text-right"
                      onClick={(e) => e.stopPropagation()}
                    >
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label="Archive response"
                        className="text-[var(--pc-danger)]"
                        onClick={() => setArchivingId(r.id)}
                      >
                        <Archive size={15} />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          </>
        )}
      </div>

      {/* Pagination */}
      {total > PAGE_SIZE && (
        <div className="flex items-center justify-between text-xs text-[var(--pc-text-muted)]">
          <span>
            Showing {offset + 1}–{Math.min(offset + PAGE_SIZE, total)} of {total}
          </span>
          <div className="flex gap-2">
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

      {/* Response Detail Modal (fixes truncated-cell UX) */}
      <Dialog open={detail !== null} onOpenChange={(o) => !o && setDetail(null)}>
        <DialogBackdrop className="pc-dialog-backdrop" />
        <DialogContent className="pc-dialog-content">
          {detail && (
            <>
              <div className="flex items-start justify-between gap-3">
                <div>
                  <DialogTitle className="text-lg font-semibold">
                    Response details
                  </DialogTitle>
                  <div className="text-xs text-[var(--pc-text-muted)] mt-0.5 font-mono">
                    {detail.id} · {formatDateTime(detail.completed_at || detail.started_at)}
                  </div>
                </div>
                <DialogClose className="pc-btn pc-btn--ghost pc-btn--icon" aria-label="Close">
                  <X size={16} />
                </DialogClose>
              </div>
              <div className="divide-y divide-[var(--pc-border)] border-t border-b border-[var(--pc-border)]">
                {questions.map((q) => (
                  <div key={q.id} className="py-3 space-y-1">
                    <div className="text-xs font-medium text-[var(--pc-text-muted)]">
                      {q.title || q.type}
                    </div>
                    <div className="text-sm whitespace-pre-wrap break-words">
                      {formatAnswerDisplay(detail.answers[q.id])}
                    </div>
                  </div>
                ))}
              </div>
              <div className="flex items-center justify-between gap-2 pt-1 flex-wrap">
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
                    variant="danger"
                    size="sm"
                    onClick={() => setArchivingId(detail.id)}
                  >
                    <Archive size={14} />
                    Archive
                  </Button>
                </div>
                <DialogClose className="pc-btn pc-btn--secondary pc-btn--sm">
                  Close
                </DialogClose>
              </div>
            </>
          )}
        </DialogContent>
      </Dialog>

      {/* Archive Response Confirmation */}
      <AlertDialog
        open={archivingId !== null}
        onOpenChange={(o) => !o && setArchivingId(null)}
      >
        <AlertDialogBackdrop className="pc-dialog-backdrop" />
        <AlertDialogContent className="pc-dialog-content">
          <AlertDialogTitle className="text-lg font-semibold">
            Archive this response?
          </AlertDialogTitle>
          <AlertDialogDescription className="text-sm text-[var(--pc-text-muted)]">
            It will be hidden from response stats and CSV exports while remaining in
            database history.
          </AlertDialogDescription>
          <div className="flex justify-end gap-2 pt-1">
            <AlertDialogClose className="pc-btn pc-btn--secondary">
              Cancel
            </AlertDialogClose>
            <Button
              variant="danger"
              onClick={() => archivingId && void handleArchiveResponse(archivingId)}
            >
              Archive
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

function formatDateTime(iso: string): string {
  if (!iso) return "—";
  const d = new Date(iso.replace(" ", "T"));
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}
