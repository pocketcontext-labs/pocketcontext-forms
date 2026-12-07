import { useEffect, useRef, useState } from "react";
import { Archive, ImagePlus, X } from "lucide-react";
import { api } from "../api";
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  Button,
  Switch,
  toast,
} from "../components/ui/primitives";
import type { FormRecord, ThemeId } from "../forms/types";
import { THEMES } from "../forms/types";

export function SettingsTab({
  form,
  onFormChange,
  onArchived,
  onSaveStatus,
}: {
  form: FormRecord;
  onFormChange: (next: FormRecord) => void;
  onArchived: () => void;
  onSaveStatus: (state: "saved" | "saving" | "error") => void;
}) {
  const [title, setTitle] = useState(form.title);
  const [slug, setSlug] = useState(form.slug);
  const [slugError, setSlugError] = useState("");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    setTitle(form.title);
    setSlug(form.slug);
  }, [form.id]);

  const persistUpdate = async (patch: Record<string, unknown>) => {
    onSaveStatus("saving");
    setSlugError("");
    try {
      const res = await api.writeOp<{ form: FormRecord }>("form.update", {
        form_id: form.id,
        ...patch,
      });
      onFormChange(res.form);
      onSaveStatus("saved");
    } catch (e) {
      onSaveStatus("error");
      const msg = e instanceof Error ? e.message : String(e);
      if ("slug" in patch) setSlugError(msg);
      toast({ title: "Could not save settings", description: msg });
    }
  };

  const scheduleUpdate = (patch: Record<string, unknown>, ms = 600) => {
    if (timerRef.current) clearTimeout(timerRef.current);
    onSaveStatus("saving");
    timerRef.current = setTimeout(() => void persistUpdate(patch), ms);
  };

  const handleUploadLogo = async (file: File) => {
    onSaveStatus("saving");
    try {
      const asset = await api.uploadAsset(form.id, "logo", file);
      await persistUpdate({ logo_asset_id: asset.id });
    } catch (e) {
      onSaveStatus("error");
      toast({ title: "Logo upload failed", description: String(e) });
    }
  };

  const handleArchive = async () => {
    try {
      await api.writeOp("form.archive", { form_id: form.id });
      setConfirmOpen(false);
      toast({ title: "Form archived" });
      onArchived();
    } catch (e) {
      toast({ title: "Could not archive form", description: String(e) });
    }
  };

  return (
    <div className="max-w-2xl space-y-5 sm:space-y-6">
      <section className="pc-card p-4 sm:p-6 space-y-5">
        <h2 className="text-base font-semibold">General</h2>

        <label className="block space-y-1.5 text-sm font-medium">
          <span>Title</span>
          <input
            type="text"
            maxLength={120}
            value={title}
            onChange={(e) => {
              setTitle(e.target.value);
              if (e.target.value.trim()) {
                scheduleUpdate({ title: e.target.value.trim() });
              }
            }}
            className="pc-input"
          />
        </label>

        <div className="space-y-1.5">
          <label className="block text-sm font-medium" htmlFor="form-slug-input">
            Public address
          </label>
          <div className="rounded-lg border border-[var(--pc-border-strong)] bg-[var(--pc-surface)] overflow-hidden focus-within:border-[var(--pc-accent)] focus-within:ring-2 focus-within:ring-[var(--pc-accent)]/25">
            <div className="px-3 py-1.5 bg-[var(--pc-surface-subtle)] border-b border-[var(--pc-border)] text-xs font-mono text-[var(--pc-text-muted)] break-all">
              {window.location.origin}/f/
            </div>
            <input
              id="form-slug-input"
              type="text"
              maxLength={60}
              value={slug}
              onChange={(e) => {
                const next = e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, "");
                setSlug(next);
                if (next.length >= 3) {
                  scheduleUpdate({ slug: next }, 700);
                }
              }}
              className="w-full min-w-0 px-3 py-2 bg-transparent text-[var(--pc-text)] font-mono text-sm border-0 focus:outline-none"
            />
          </div>
          {slugError && (
            <p className="text-xs text-[var(--pc-danger)]">{slugError}</p>
          )}
        </div>

        <div className="flex items-center justify-between gap-4 pt-3 border-t border-[var(--pc-border)]">
          <div className="min-w-0">
            <div className="text-sm font-medium">Show progress bar</div>
            <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              Displays completion progress across the top of the public form.
            </div>
          </div>
          <Switch
            checked={form.settings.showProgress}
            aria-label="Show progress bar"
            onCheckedChange={(checked) =>
              void persistUpdate({
                settings: { ...form.settings, showProgress: checked },
              })
            }
          />
        </div>

        <div className="flex items-center justify-between gap-4 pt-3 border-t border-[var(--pc-border)]">
          <div className="min-w-0">
            <div className="text-sm font-medium">Allow iframe embedding</div>
            <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              Permits embedding{" "}
              <code className="break-all rounded bg-[var(--pc-surface-subtle)] px-1 py-0.5">
                /f/{form.slug}
              </code>{" "}
              inside third-party websites.
            </div>
          </div>
          <Switch
            checked={form.settings.allowEmbed}
            aria-label="Allow iframe embedding"
            onCheckedChange={(checked) =>
              void persistUpdate({
                settings: { ...form.settings, allowEmbed: checked },
              })
            }
          />
        </div>
      </section>

      <section className="pc-card p-4 sm:p-6 space-y-5">
        <h2 className="text-base font-semibold">Appearance</h2>

        <div className="space-y-2.5">
          <div className="text-sm font-medium">Respondent theme</div>
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5">
            {THEMES.map((t) => {
              const active = form.theme === t.id;
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => void persistUpdate({ theme: t.id as ThemeId })}
                  className={`flex items-center gap-2.5 p-2.5 rounded-lg border text-left text-sm cursor-pointer transition-all ${
                    active
                      ? "border-[var(--pc-accent)] ring-2 ring-[var(--pc-accent)]/25 bg-[var(--pc-surface-subtle)]"
                      : "border-[var(--pc-border)] bg-[var(--pc-surface)] hover:border-[var(--pc-border-strong)]"
                  }`}
                >
                  <span
                    className="w-6 h-6 rounded-md border border-black/15 shrink-0 grid place-items-center"
                    style={{ background: t.bg }}
                  >
                    <span
                      className="w-2.5 h-2.5 rounded-full"
                      style={{ background: t.accent }}
                    />
                  </span>
                  <span className="font-medium truncate">{t.label}</span>
                </button>
              );
            })}
          </div>
        </div>

        <div className="pt-3 border-t border-[var(--pc-border)] space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="text-sm font-medium">Form logo</div>
              <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
                PNG, JPEG, WebP, or GIF up to 2 MiB. Shown above questions.
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              {form.logo_url && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => void persistUpdate({ logo_asset_id: "" })}
                >
                  <X size={14} />
                  Remove
                </Button>
              )}
              <label className="pc-btn pc-btn--secondary pc-btn--sm cursor-pointer">
                <ImagePlus size={14} />
                {form.logo_url ? "Replace" : "Upload"}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp,image/gif"
                  className="sr-only"
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    if (file) void handleUploadLogo(file);
                    e.target.value = "";
                  }}
                />
              </label>
            </div>
          </div>
          {form.logo_url && (
            <div className="p-3 rounded-lg bg-[var(--pc-surface-subtle)] inline-block">
              <img
                src={form.logo_url}
                alt="Form logo"
                className="max-h-12 max-w-[200px] object-contain"
              />
            </div>
          )}
        </div>
      </section>

      <section className="pc-card p-4 sm:p-6 border-[var(--pc-danger)]/40 space-y-3">
        <h2 className="text-base font-semibold text-[var(--pc-danger)]">Archive form</h2>
        <p className="text-sm text-[var(--pc-text-muted)]">
          Archiving immediately closes{" "}
          <code className="break-all rounded bg-[var(--pc-surface-subtle)] px-1 py-0.5">
            /f/{form.slug}
          </code>{" "}
          and removes this form from your active dashboard while preserving historical responses in
          your database.
        </p>
        <Button variant="danger" size="sm" onClick={() => setConfirmOpen(true)}>
          <Archive size={14} />
          Archive form
        </Button>

        <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
          <AlertDialogBackdrop className="pc-dialog-backdrop" />
          <AlertDialogContent className="pc-dialog-content space-y-4">
            <AlertDialogTitle className="text-lg font-semibold">
              Archive “{form.title}”?
            </AlertDialogTitle>
            <AlertDialogDescription className="text-sm text-[var(--pc-text-muted)]">
              The public link <code>/f/{form.slug}</code> will immediately stop accepting
              responses. Records remain preserved in backups and SQL history.
            </AlertDialogDescription>
            <div className="flex justify-end gap-2 pt-2">
              <AlertDialogClose className="pc-btn pc-btn--secondary">
                Cancel
              </AlertDialogClose>
              <Button variant="danger" onClick={() => void handleArchive()}>
                Archive form
              </Button>
            </div>
          </AlertDialogContent>
        </AlertDialog>
      </section>
    </div>
  );
}
