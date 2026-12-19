import { useEffect, useRef, useState } from "react";
import { Archive, ImagePlus, RotateCcw, Send, Webhook, X } from "lucide-react";
import { api } from "../api";
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  Button,
  SegmentedControl,
  SegmentedControlItem,
  Switch,
  toast,
} from "../components/ui/primitives";
import type {
  CustomTheme,
  CustomThemeFont,
  CustomThemeRadius,
  FormRecord,
  ThemeId,
} from "../forms/types";
import { THEMES, cleanCustomTheme, isValidHexColor } from "../forms/types";

type ColorFieldKey =
  | "bg"
  | "text"
  | "muted"
  | "accent"
  | "accentText"
  | "field"
  | "fieldBorder";

const COLOR_FIELDS: { key: ColorFieldKey; label: string }[] = [
  { key: "bg", label: "Background" },
  { key: "text", label: "Text" },
  { key: "muted", label: "Muted text" },
  { key: "accent", label: "Accent" },
  { key: "accentText", label: "Accent button text" },
  { key: "field", label: "Input background" },
  { key: "fieldBorder", label: "Input border" },
];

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
  const [minSubmitMs, setMinSubmitMs] = useState(String(form.settings.minSubmitMs ?? 1500));
  const [blockedDomainsText, setBlockedDomainsText] = useState(
    (form.settings.blockedDomains || []).join("\n"),
  );
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [webhookUrl, setWebhookUrl] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [webhookFormat, setWebhookFormat] = useState(form.notify_webhook_format || "auto");
  const [savingWebhook, setSavingWebhook] = useState(false);
  const [testingWebhook, setTestingWebhook] = useState(false);
  const [colorDrafts, setColorDrafts] = useState<Partial<Record<ColorFieldKey, string>>>({});
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingPatchRef = useRef<Record<string, unknown> | null>(null);
  const formRef = useRef(form);
  formRef.current = form;

  useEffect(() => {
    setTitle(form.title);
    setSlug(form.slug);
    setMinSubmitMs(String(form.settings.minSubmitMs ?? 1500));
    setBlockedDomainsText((form.settings.blockedDomains || []).join("\n"));
    setWebhookUrl("");
    setWebhookSecret("");
    setWebhookFormat(form.notify_webhook_format || "auto");
    setColorDrafts({});
  }, [form.id]);

  const persistUpdate = async (patch: Record<string, unknown>) => {
    if (timerRef.current) {
      clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    pendingPatchRef.current = null;
    onSaveStatus("saving");
    setSlugError("");
    try {
      const res = await api.writeOp<{ form: FormRecord }>("form.update", {
        form_id: formRef.current.id,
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
    pendingPatchRef.current = { ...(pendingPatchRef.current || {}), ...patch };
    onSaveStatus("saving");
    timerRef.current = setTimeout(() => {
      const next = pendingPatchRef.current;
      if (next) void persistUpdate(next);
    }, ms);
  };

  useEffect(() => {
    return () => {
      if (timerRef.current) {
        clearTimeout(timerRef.current);
        timerRef.current = null;
      }
      if (pendingPatchRef.current) {
        const next = pendingPatchRef.current;
        pendingPatchRef.current = null;
        void api.writeOp("form.update", { form_id: formRef.current.id, ...next }).catch(() => {});
      }
    };
  }, []);

  const basePreset = THEMES.find((t) => t.id === form.theme) || THEMES[0];
  const activeCustomTheme: CustomTheme = form.settings.customTheme || {};
  const hasCustomOverrides = Boolean(cleanCustomTheme(activeCustomTheme));
  const isTransparentBg = activeCustomTheme.bg === "transparent";

  const applyCustomTheme = (nextRaw: CustomTheme | null, immediate = false) => {
    const cleaned = cleanCustomTheme(nextRaw);
    const nextSettings = {
      ...form.settings,
      customTheme: cleaned,
    };
    onFormChange({
      ...form,
      settings: nextSettings,
    });
    const payload = {
      settings: {
        ...form.settings,
        customTheme: cleaned ?? null,
      },
    };
    if (immediate) {
      void persistUpdate(payload);
    } else {
      scheduleUpdate(payload, 350);
    }
  };

  const updateColorOverride = (key: ColorFieldKey, rawValue: string, immediate = false) => {
    const trimmed = rawValue.trim();
    const next: CustomTheme = { ...activeCustomTheme };
    if (trimmed === "") {
      delete next[key];
      applyCustomTheme(next, immediate);
      return;
    }
    if (key === "bg" && trimmed.toLowerCase() === "transparent") {
      next.bg = "transparent";
      applyCustomTheme(next, immediate);
      return;
    }
    if (isValidHexColor(trimmed)) {
      next[key] = trimmed.toLowerCase();
      applyCustomTheme(next, immediate);
    }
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

        <div className="flex flex-wrap items-center justify-between gap-4 pt-3 border-t border-[var(--pc-border)]">
          <div className="min-w-0">
            <div className="text-sm font-medium">Form layout</div>
            <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              Show one question per step or display every field in one step.
            </div>
          </div>
          <SegmentedControl
            aria-label="Form layout"
            value={form.settings.layout || "conversational"}
            onValueChange={(val) => {
              if (val !== "conversational" && val !== "classic") return;
              void persistUpdate({
                settings: { ...form.settings, layout: val },
              });
            }}
            className="pc-seg"
          >
            <SegmentedControlItem value="conversational" className="pc-seg-item">
              One at a time
            </SegmentedControlItem>
            <SegmentedControlItem value="classic" className="pc-seg-item">
              All in one step
            </SegmentedControlItem>
          </SegmentedControl>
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

        <div className="pt-4 border-t border-[var(--pc-border)] space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="text-sm font-medium">Custom appearance</div>
              <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
                Override the selected theme preset with custom colors, typography, and corner
                style.
              </div>
            </div>
            <Button
              variant="ghost"
              size="sm"
              disabled={!hasCustomOverrides}
              onClick={() => {
                setColorDrafts({});
                applyCustomTheme(null, true);
              }}
            >
              <RotateCcw size={14} />
              Reset to preset
            </Button>
          </div>

          <div className="flex items-center justify-between gap-4 rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface-subtle)]/60 px-3.5 py-2.5">
            <div className="min-w-0">
              <div className="text-sm font-medium">Transparent background (for embeds)</div>
              <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
                Lets the host page surface show through when embedded in an iframe.
              </div>
            </div>
            <Switch
              checked={isTransparentBg}
              aria-label="Transparent background (for embeds)"
              onCheckedChange={(checked) => {
                setColorDrafts((prev) => {
                  const copy = { ...prev };
                  delete copy.bg;
                  return copy;
                });
                const next: CustomTheme = { ...activeCustomTheme };
                if (checked) {
                  next.bg = "transparent";
                } else {
                  delete next.bg;
                }
                applyCustomTheme(next, true);
              }}
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {COLOR_FIELDS.map(({ key, label }) => {
              const savedVal = activeCustomTheme[key] || "";
              const draftVal = key in colorDrafts ? colorDrafts[key] ?? "" : savedVal;
              const fallbackHex = basePreset[key];
              const isBgTransparent = key === "bg" && isTransparentBg;
              const pickerValue = isValidHexColor(draftVal)
                ? draftVal.toLowerCase()
                : isValidHexColor(savedVal)
                  ? savedVal.toLowerCase()
                  : fallbackHex;
              const hasInvalidDraft =
                !isBgTransparent &&
                draftVal.trim() !== "" &&
                !isValidHexColor(draftVal);

              return (
                <div key={key} className="space-y-1">
                  <label
                    htmlFor={`custom-color-${key}`}
                    className="block text-xs font-medium text-[var(--pc-text)]"
                  >
                    {label}
                  </label>
                  <div className="flex items-center gap-1.5">
                    <input
                      type="color"
                      aria-label={`${label} color picker`}
                      disabled={isBgTransparent}
                      value={pickerValue}
                      onChange={(e) => {
                        const hex = e.target.value.toLowerCase();
                        setColorDrafts((prev) => ({ ...prev, [key]: hex }));
                        updateColorOverride(key, hex, false);
                      }}
                      className="h-9 w-9 shrink-0 cursor-pointer rounded-md border border-[var(--pc-border-strong)] bg-[var(--pc-surface)] p-0.5 disabled:cursor-not-allowed disabled:opacity-50"
                    />
                    <input
                      id={`custom-color-${key}`}
                      type="text"
                      spellCheck={false}
                      disabled={isBgTransparent}
                      value={isBgTransparent ? "transparent" : draftVal}
                      placeholder={fallbackHex}
                      maxLength={11}
                      onChange={(e) => {
                        const val = e.target.value;
                        setColorDrafts((prev) => ({ ...prev, [key]: val }));
                        if (val.trim() === "" || isValidHexColor(val)) {
                          updateColorOverride(key, val, false);
                        }
                      }}
                      onBlur={() => {
                        if (hasInvalidDraft) {
                          setColorDrafts((prev) => {
                            const copy = { ...prev };
                            delete copy[key];
                            return copy;
                          });
                        }
                      }}
                      className={`pc-input font-mono text-xs min-w-0 flex-1 ${
                        hasInvalidDraft ? "border-[var(--pc-danger)]" : ""
                      }`}
                    />
                    {savedVal && !isBgTransparent && (
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label={`Clear ${label} override`}
                        onClick={() => {
                          setColorDrafts((prev) => {
                            const copy = { ...prev };
                            delete copy[key];
                            return copy;
                          });
                          updateColorOverride(key, "", true);
                        }}
                      >
                        <X size={13} />
                      </Button>
                    )}
                  </div>
                  {hasInvalidDraft && (
                    <p className="text-[11px] text-[var(--pc-danger)]">
                      Use a 6-digit hex color like {fallbackHex}.
                    </p>
                  )}
                </div>
              );
            })}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
            <label className="block space-y-1.5 text-xs font-medium">
              <span>Font</span>
              <select
                aria-label="Custom font"
                value={activeCustomTheme.font === "sans" ? "" : activeCustomTheme.font || ""}
                onChange={(e) => {
                  const val = e.target.value as CustomThemeFont;
                  const next: CustomTheme = { ...activeCustomTheme };
                  if (val) {
                    next.font = val;
                  } else {
                    delete next.font;
                  }
                  applyCustomTheme(next, true);
                }}
                className="pc-select"
              >
                <option value="">Default</option>
                <option value="plex">IBM Plex Sans</option>
                <option value="serif">Serif</option>
                <option value="mono">Monospace</option>
              </select>
            </label>

            <div className="space-y-1.5">
              <span className="block text-xs font-medium">Corners</span>
              <SegmentedControl
                aria-label="Corner radius"
                value={activeCustomTheme.radius || "md"}
                onValueChange={(val) => {
                  if (!val) return;
                  const next: CustomTheme = {
                    ...activeCustomTheme,
                    radius: val as CustomThemeRadius,
                  };
                  applyCustomTheme(next, true);
                }}
                className="pc-seg w-full"
              >
                <SegmentedControlItem value="sm" className="pc-seg-item flex-1">
                  Sharp
                </SegmentedControlItem>
                <SegmentedControlItem value="md" className="pc-seg-item flex-1">
                  Rounded
                </SegmentedControlItem>
                <SegmentedControlItem value="lg" className="pc-seg-item flex-1">
                  Soft
                </SegmentedControlItem>
              </SegmentedControl>
            </div>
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

      <section className="pc-card p-4 sm:p-6 space-y-4">
        <div className="flex items-center gap-2">
          <Webhook size={16} className="text-[var(--pc-accent)] shrink-0" />
          <div>
            <h2 className="text-base font-semibold">Webhook notifications</h2>
            <p className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              POST completed responses to PocketContext Flow, Slack, Discord, ntfy, or any HTTPS endpoint. Signed with{" "}
              <code className="font-mono">X-PocketContext-Signature: sha256=…</code> when a secret is set.
            </p>
          </div>
        </div>

        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setSavingWebhook(true);
            try {
              const patch: Record<string, unknown> = {
                notify_webhook_format: webhookFormat,
              };
              if (webhookUrl.trim()) patch.notify_webhook_url = webhookUrl.trim();
              if (webhookSecret.trim()) patch.notify_webhook_secret = webhookSecret.trim();
              await persistUpdate(patch);
              setWebhookUrl("");
              setWebhookSecret("");
              toast({ title: "Webhook settings saved" });
            } finally {
              setSavingWebhook(false);
            }
          }}
          className="space-y-3"
        >
          <div className="grid grid-cols-1 sm:grid-cols-[1fr_140px] gap-2.5">
            <label className="block space-y-1 text-xs font-medium text-[var(--pc-text-muted)]">
              <span>Webhook URL (write-only)</span>
              <input
                type="url"
                value={webhookUrl}
                onChange={(e) => setWebhookUrl(e.target.value)}
                placeholder={
                  form.webhook_configured
                    ? "Saved (••••••••) — enter new URL to replace"
                    : "https://your-flow.pocketcontext.store/hooks/lead"
                }
                className="pc-input w-full text-xs font-mono text-[var(--pc-text)]"
              />
            </label>
            <label className="block space-y-1 text-xs font-medium text-[var(--pc-text-muted)]">
              <span>Format</span>
              <select
                value={webhookFormat}
                onChange={(e) => setWebhookFormat(e.target.value)}
                aria-label="Webhook format"
                className="pc-select w-full text-xs font-mono text-[var(--pc-text)]"
              >
                <option value="auto">auto</option>
                <option value="generic">generic</option>
                <option value="slack">slack</option>
                <option value="discord">discord</option>
                <option value="ntfy">ntfy</option>
              </select>
            </label>
          </div>

          <label className="block space-y-1 text-xs font-medium text-[var(--pc-text-muted)]">
            <span>Webhook signing secret (optional, write-only HMAC-SHA256)</span>
            <input
              type="password"
              value={webhookSecret}
              onChange={(e) => setWebhookSecret(e.target.value)}
              autoComplete="new-password"
              placeholder={
                form.webhook_secret_configured
                  ? "Saved (••••••••) — enter new secret to replace"
                  : "whsec_… (for PocketContext Flow X-PocketContext-Signature)"
              }
              className="pc-input w-full text-xs font-mono text-[var(--pc-text)]"
            />
          </label>

          {form.webhook_last_delivery_at && (
            <div className="rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface-subtle)]/50 px-3 py-2 text-[11px] flex flex-wrap items-center justify-between gap-2">
              <span className={form.webhook_last_error ? "text-amber-700 dark:text-amber-300" : "text-[var(--pc-text-muted)]"}>
                Last webhook delivery:{" "}
                <strong className="font-mono">
                  {form.webhook_last_status ? `HTTP ${form.webhook_last_status}` : "error"}
                </strong>
                {form.webhook_last_error ? ` — ${form.webhook_last_error}` : " — delivered"}
              </span>
              <span className="font-mono text-[var(--pc-text-muted)]">
                {form.webhook_last_delivery_at.slice(0, 19).replace("T", " ")} UTC
              </span>
            </div>
          )}

          <div className="flex flex-wrap items-center gap-2 pt-0.5">
            <Button type="submit" variant="primary" size="sm" disabled={savingWebhook}>
              {savingWebhook ? "Saving…" : "Save webhook"}
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={testingWebhook || !form.webhook_configured}
              onClick={async () => {
                setTestingWebhook(true);
                try {
                  const res = await api.writeOp<{ ok: boolean; form?: FormRecord }>("form.test_alert", {
                    form_id: formRef.current.id,
                  });
                  if (res.form) onFormChange(res.form);
                  toast({ title: "Test webhook delivered" });
                } catch (err) {
                  toast({
                    title: "Webhook test failed",
                    description: err instanceof Error ? err.message : "Could not deliver webhook",
                  });
                } finally {
                  setTestingWebhook(false);
                }
              }}
            >
              <Send size={13} /> {testingWebhook ? "Sending…" : "Send test"}
            </Button>
            {form.webhook_secret_configured && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={savingWebhook}
                onClick={async () => {
                  setSavingWebhook(true);
                  try {
                    await persistUpdate({ notify_webhook_secret: "" });
                    setWebhookSecret("");
                    toast({ title: "Webhook signing secret cleared" });
                  } finally {
                    setSavingWebhook(false);
                  }
                }}
              >
                Clear secret
              </Button>
            )}
            {form.webhook_configured && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={savingWebhook}
                onClick={async () => {
                  setSavingWebhook(true);
                  try {
                    await persistUpdate({ notify_webhook_url: "", notify_webhook_secret: "" });
                    setWebhookUrl("");
                    setWebhookSecret("");
                    toast({ title: "Webhook cleared" });
                  } finally {
                    setSavingWebhook(false);
                  }
                }}
              >
                Clear webhook
              </Button>
            )}
          </div>
        </form>
      </section>

      <section className="pc-card p-4 sm:p-6 space-y-4">
        <div>
          <h2 className="text-base font-semibold">Anti-spam protection</h2>
          <p className="text-xs text-[var(--pc-text-muted)] mt-0.5">
            Zero-dependency proof-of-work challenge, minimum submit delay, content heuristics, and sender blocklist.
          </p>
        </div>

        <div className="flex items-center justify-between gap-4">
          <div className="min-w-0">
            <div className="text-sm font-medium">Require proof-of-work challenge</div>
            <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              Solved automatically in the background (~100 ms) to stop automated bot submissions without a CAPTCHA.
            </div>
          </div>
          <Switch
            checked={form.settings.requireChallenge !== false}
            aria-label="Require proof-of-work challenge"
            onCheckedChange={(checked) =>
              void persistUpdate({
                settings: { ...formRef.current.settings, requireChallenge: checked },
              })
            }
          />
        </div>

        <label className="block space-y-1.5 text-sm font-medium max-w-xs">
          <span>Minimum submit time (ms)</span>
          <input
            type="number"
            min={0}
            max={60000}
            step={500}
            value={minSubmitMs}
            onChange={(e) => setMinSubmitMs(e.target.value)}
            onBlur={() => {
              const parsed = Math.max(0, Math.min(60000, Number.parseInt(minSubmitMs, 10) || 0));
              setMinSubmitMs(String(parsed));
              if (parsed !== (formRef.current.settings.minSubmitMs ?? 1500)) {
                void persistUpdate({
                  settings: { ...formRef.current.settings, minSubmitMs: parsed },
                });
              }
            }}
            className="pc-input"
          />
          <span className="block text-xs font-normal text-[var(--pc-text-muted)]">
            Submissions completed faster than this threshold are flagged as spam (recommended: 1500–3000 ms).
          </span>
        </label>

        <label className="block space-y-1.5 text-sm font-medium">
          <span>Blocked domains or emails</span>
          <textarea
            rows={3}
            value={blockedDomainsText}
            onChange={(e) => setBlockedDomainsText(e.target.value)}
            onBlur={() => {
              const list = blockedDomainsText
                .split(/[\n,;]+/)
                .map((s) => s.trim())
                .filter(Boolean);
              void persistUpdate({
                settings: { ...formRef.current.settings, blockedDomains: list },
              });
            }}
            placeholder="spamdomain.com&#10;bot@example.org"
            className="pc-input font-mono text-xs"
          />
          <span className="block text-xs font-normal text-[var(--pc-text-muted)]">
            One domain or exact email per line. Matching submissions are routed to Spam without triggering notifications.
          </span>
        </label>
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
