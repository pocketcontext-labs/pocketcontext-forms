import { Check, Copy, ExternalLink, Globe } from "lucide-react";
import { useState } from "react";
import { Button, toast } from "../components/ui/primitives";
import type { FormRecord } from "../forms/types";

export function ShareTab({
  form,
  customDomain,
  onPublish,
}: {
  form: FormRecord;
  customDomain?: string;
  onPublish: () => Promise<void>;
}) {
  const [copiedLink, setCopiedLink] = useState(false);
  const [copiedEmbed, setCopiedEmbed] = useState(false);
  const publicOrigin = customDomain ? `https://${customDomain}` : window.location.origin;
  const publicUrl = `${publicOrigin}/f/${form.slug}`;
  const embedUrl = `${publicUrl}?embed=1`;
  const isTransparent = form.settings.customTheme?.bg === "transparent";
  const escapedTitle = form.title.replace(/"/g, "&quot;");
  const embedStyle = isTransparent
    ? "width:100%;height:520px;border:0;background:transparent"
    : "width:100%;height:520px;border:0;border-radius:14px";
  const embedCode = isTransparent
    ? `<iframe src="${embedUrl}" title="${escapedTitle}" allowtransparency="true" style="${embedStyle}" loading="lazy"></iframe>`
    : `<iframe src="${embedUrl}" title="${escapedTitle}" style="${embedStyle}" loading="lazy"></iframe>`;

  const copyText = async (text: string, which: "link" | "embed") => {
    try {
      await navigator.clipboard.writeText(text);
      if (which === "link") {
        setCopiedLink(true);
        setTimeout(() => setCopiedLink(false), 1800);
      } else {
        setCopiedEmbed(true);
        setTimeout(() => setCopiedEmbed(false), 1800);
      }
      toast({ title: which === "link" ? "Link copied" : "Embed code copied" });
    } catch {
      toast({ title: "Copy failed", description: "Select and copy the text manually." });
    }
  };

  return (
    <div className="max-w-2xl space-y-5">
      {form.status !== "published" && (
        <div className="pc-card p-4 sm:p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-3 sm:gap-4 bg-[var(--pc-accent-soft)] border-[var(--pc-accent)]/30">
          <div className="flex items-start gap-3 min-w-0">
            <Globe size={18} className="text-[var(--pc-accent)] mt-0.5 shrink-0" />
            <div className="min-w-0">
              <div className="text-sm font-semibold">This form is currently a draft</div>
              <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
                Publish it so respondents can open and submit answers at the link below.
              </div>
            </div>
          </div>
          <Button variant="primary" size="sm" className="self-start sm:self-auto" onClick={() => onPublish()}>
            Publish now
          </Button>
        </div>
      )}

      <section className="pc-card p-4 sm:p-6 space-y-3">
        <h2 className="text-base font-semibold">Direct link</h2>
        <p className="text-xs text-[var(--pc-text-muted)]">
          Share this URL directly with respondents.
        </p>
        <div className="flex flex-col sm:flex-row sm:items-center gap-2">
          <input
            readOnly
            value={publicUrl}
            aria-label="Direct form URL"
            className="pc-input font-mono text-sm"
            onFocus={(e) => e.target.select()}
          />
          <div className="flex items-center gap-2 shrink-0">
            <Button
              variant="secondary"
              onClick={() => void copyText(publicUrl, "link")}
            >
              {copiedLink ? <Check size={15} /> : <Copy size={15} />}
              {copiedLink ? "Copied" : "Copy"}
            </Button>
            {form.status === "published" && (
              <a
                href={publicUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="pc-btn pc-btn--primary"
              >
                Open
                <ExternalLink size={14} />
              </a>
            )}
          </div>
        </div>
      </section>

      <section className="pc-card p-4 sm:p-6 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">Embed in a web page</h2>
          {!form.settings.allowEmbed && (
            <span className="pc-chip pc-chip--draft">Embedding disabled in Settings</span>
          )}
        </div>
        <p className="text-xs text-[var(--pc-text-muted)]">
          Paste this snippet into your website HTML. Submissions stay same-origin inside
          the frame with strict CSP isolation. When embedded with{" "}
          <code className="rounded bg-[var(--pc-surface-subtle)] px-1 py-0.5">?embed=1</code>,
          the frame also posts{" "}
          <code className="rounded bg-[var(--pc-surface-subtle)] px-1 py-0.5">
            {`{ type: "pocketcontext-forms:resize", slug, height }`}
          </code>{" "}
          messages so your page can optionally auto-resize the iframe height.
        </p>
        <textarea
          readOnly
          rows={3}
          value={embedCode}
          aria-label="Iframe embed snippet"
          className="pc-textarea font-mono text-xs"
          onFocus={(e) => e.target.select()}
        />
        <div>
          <Button
            variant="secondary"
            size="sm"
            disabled={!form.settings.allowEmbed}
            onClick={() => void copyText(embedCode, "embed")}
          >
            {copiedEmbed ? <Check size={14} /> : <Copy size={14} />}
            {copiedEmbed ? "Copied snippet" : "Copy embed snippet"}
          </Button>
        </div>
      </section>
    </div>
  );
}
