import { useEffect, useState } from "react";
import { Download, HardDrive, RotateCcw, X } from "lucide-react";
import { api, type WorkspaceCopy } from "../api";
import {
  Button,
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  toast,
} from "../components/ui/primitives";

export function BackupsDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [copies, setCopies] = useState<WorkspaceCopy[] | null>(null);
  const [busy, setBusy] = useState(false);

  const loadCopies = async () => {
    const res = await api.listWorkspaceCopies();
    setCopies(res ? res.copies || [] : null);
  };

  useEffect(() => {
    if (open) void loadCopies();
  }, [open]);

  const handleDownloadPortable = async () => {
    setBusy(true);
    try {
      const ts = new Date().toISOString().replace(/[:.]/g, "-").slice(0, 19);
      await api.downloadAuthenticated(
        "/api/forms/portable-backup",
        `pocketcontext-forms-backup-${ts}.zip`,
      );
      toast({ title: "Portable backup downloaded" });
    } catch (e) {
      toast({ title: "Backup export failed", description: String(e) });
    } finally {
      setBusy(false);
    }
  };

  const handleCreateCopy = async () => {
    setBusy(true);
    try {
      await api.createWorkspaceCopy("Manual snapshot");
      await loadCopies();
      toast({ title: "Workspace snapshot saved" });
    } catch (e) {
      toast({ title: "Snapshot failed", description: String(e) });
    } finally {
      setBusy(false);
    }
  };

  const handleRestoreCopy = async (id: string) => {
    setBusy(true);
    try {
      await api.restoreWorkspaceCopy(id);
      toast({
        title: "Workspace restored",
        description: "Reloading to show the restored state.",
      });
      window.location.reload();
    } catch (e) {
      toast({ title: "Restore failed", description: String(e) });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogBackdrop className="pc-dialog-backdrop" />
      <DialogContent className="pc-dialog-content space-y-5">
        <div className="flex items-start justify-between gap-3">
          <div>
            <DialogTitle className="text-lg font-semibold">
              Backups
            </DialogTitle>
            <DialogDescription className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              Download a full copy of your forms, responses, and uploaded images anytime.
            </DialogDescription>
          </div>
          <DialogClose className="pc-btn pc-btn--ghost pc-btn--icon" aria-label="Close">
            <X size={16} />
          </DialogClose>
        </div>

        <div className="pc-card p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3 bg-[var(--pc-surface-subtle)]/50">
          <div className="min-w-0">
            <div className="text-sm font-medium">Full backup (.zip)</div>
            <div className="text-xs text-[var(--pc-text-muted)]">
              Save a copy on your computer or move your forms to another host.
            </div>
          </div>
          <Button
            variant="primary"
            size="sm"
            className="self-start sm:self-auto"
            disabled={busy}
            onClick={() => void handleDownloadPortable()}
          >
            <Download size={14} />
            Download backup
          </Button>
        </div>

        {copies !== null && (
          <div className="space-y-3 pt-2 border-t border-[var(--pc-border)]">
            <div className="flex items-center justify-between">
              <div className="text-sm font-medium flex items-center gap-1.5">
                <HardDrive size={15} />
                Saved copies
              </div>
              <Button
                variant="secondary"
                size="sm"
                disabled={busy}
                onClick={() => void handleCreateCopy()}
              >
                Save copy
              </Button>
            </div>
            {copies.length === 0 ? (
              <p className="text-xs text-[var(--pc-text-muted)]">
                No copies saved yet.
              </p>
            ) : (
              <ul className="space-y-2 max-h-48 overflow-y-auto">
                {copies.map((c) => (
                  <li
                    key={c.id}
                    className="flex items-center justify-between gap-2 text-xs p-2.5 rounded-lg border border-[var(--pc-border)]"
                  >
                    <div className="min-w-0">
                      <div className="font-medium truncate">
                        {c.note || "Saved copy"}
                      </div>
                      <div className="text-[var(--pc-text-muted)]">
                        {formatCopyDate(c.created_at)} · {formatCopySize(c.size_bytes)}
                      </div>
                    </div>
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={busy}
                      onClick={() => void handleRestoreCopy(c.id)}
                    >
                      <RotateCcw size={13} />
                      Restore
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}

function formatCopyDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function formatCopySize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}
