import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Copy, ExternalLink, Globe, LifeBuoy } from "lucide-react";

export interface CustomDomainStatus {
  hostname: string;
  manage_url?: string;
  support_url?: string;
}

interface CustomDomainCardProps {
  primaryDomain?: string;
  runtimeDomain?: string;
  originDescription: string;
  activeDescription?: string;
  subtitle?: string;
  loadDomain: () => Promise<CustomDomainStatus>;
  onUpdated?: () => void;
}

export function CustomDomainCard({
  primaryDomain,
  runtimeDomain,
  originDescription,
  activeDescription,
  subtitle,
  loadDomain,
  onUpdated,
}: CustomDomainCardProps) {
  const [status, setStatus] = useState<CustomDomainStatus | null>(null);
  const [copied, setCopied] = useState(false);
  const lastHostRef = useRef<string | null>(null);

  const refresh = useCallback(async () => {
    try {
      const res = await loadDomain();
      const nextHost = res.hostname || "";
      if (lastHostRef.current !== null && lastHostRef.current !== nextHost) {
        onUpdated?.();
      }
      lastHostRef.current = nextHost;
      setStatus(res);
    } catch {
      // ignore transient restarts
    }
  }, [loadDomain, onUpdated]);

  useEffect(() => {
    void refresh();
    const onFocus = () => {
      if (document.visibilityState === "visible") {
        void refresh();
      }
    };
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onFocus);
    return () => {
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onFocus);
    };
  }, [refresh]);

  const activeHost = status ? status.hostname || "" : runtimeDomain || "";
  const manageUrl = status?.manage_url || "";
  const supportUrl = status?.support_url || "";

  const copyHost = async () => {
    if (!activeHost) return;
    try {
      await navigator.clipboard.writeText(`https://${activeHost}`);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // clipboard unavailable
    }
  };

  return (
    <section className="pc-card p-4 sm:p-6 space-y-4">
      <div className="flex items-start justify-between gap-3 flex-wrap">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <Globe size={16} className="text-[var(--pc-accent)] shrink-0" />
            <h2 className="text-base font-semibold">Custom Domain</h2>
            {activeHost ? (
              <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-semibold bg-emerald-50 text-emerald-700 border border-emerald-200">
                Live
              </span>
            ) : (
              <span className="inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium bg-[var(--pc-surface-subtle)] text-[var(--pc-text-muted)] border border-[var(--pc-border)]">
                Not connected
              </span>
            )}
          </div>
          {subtitle && (
            <p className="text-xs sm:text-sm text-[var(--pc-text-muted)] mt-1">{subtitle}</p>
          )}
        </div>
        <div className="flex items-center gap-2 flex-wrap shrink-0">
          {supportUrl && (
            <a
              href={supportUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface)] px-3 py-1.5 text-xs font-medium text-[var(--pc-text-muted)] hover:text-[var(--pc-text)] hover:bg-[var(--pc-surface-subtle)] no-underline shrink-0"
            >
              <LifeBuoy size={13} />
              Help &amp; Report a bug
              <ExternalLink size={12} />
            </a>
          )}
          {activeHost && manageUrl && (
            <a
              href={manageUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--pc-border-strong)] bg-[var(--pc-surface)] px-3 py-1.5 text-xs font-medium text-[var(--pc-text)] hover:bg-[var(--pc-surface-subtle)] no-underline shrink-0"
            >
              Manage in Drop
              <ExternalLink size={13} />
            </a>
          )}
        </div>
      </div>

      {activeHost ? (
        <div className="rounded-lg border border-[var(--pc-border)] bg-[var(--pc-surface-subtle)] px-3.5 py-3 flex items-center justify-between gap-3 flex-wrap">
          <div className="min-w-0">
            <a
              href={`https://${activeHost}`}
              target="_blank"
              rel="noopener noreferrer"
              className="font-mono text-sm font-semibold text-[var(--pc-text)] hover:underline break-all"
            >
              https://{activeHost}
            </a>
            <div className="text-xs text-[var(--pc-text-muted)] mt-0.5">
              {activeDescription ||
                "Used automatically for public form links (/f/slug). Studio & MCP stay on your Drop origin."}
            </div>
          </div>
          <button
            type="button"
            onClick={() => void copyHost()}
            className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--pc-border-strong)] bg-[var(--pc-surface)] px-2.5 py-1.5 text-xs font-medium text-[var(--pc-text)] hover:bg-[var(--pc-surface-subtle)] cursor-pointer shrink-0"
          >
            {copied ? <Check size={13} /> : <Copy size={13} />}
            {copied ? "Copied" : "Copy"}
          </button>
        </div>
      ) : (
        <div className="rounded-lg border border-dashed border-[var(--pc-border-strong)] px-4 py-3.5 flex items-center justify-between gap-4 flex-wrap">
          <div className="min-w-0 space-y-0.5">
            <div className="text-xs font-medium text-[var(--pc-text)]">
              Connect your own domain (e.g. forms.yourdomain.com)
            </div>
            <div className="text-xs text-[var(--pc-text-muted)]">
              DNS verification, HTTPS certificates, and billing are managed in PocketContext Drop.
              This page updates automatically when you return.
            </div>
          </div>
          {manageUrl && (
            <a
              href={manageUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 rounded-lg bg-[var(--pc-accent)] text-white px-3.5 py-2 text-xs font-semibold hover:opacity-95 no-underline shrink-0"
            >
              Connect custom domain in Drop
              <ExternalLink size={13} />
            </a>
          )}
        </div>
      )}

      {primaryDomain && (
        <div className="flex items-center justify-between gap-3 pt-2 border-t border-[var(--pc-border)] text-xs">
          <div className="min-w-0">
            <div className="font-mono text-[var(--pc-text)] break-all">{primaryDomain}</div>
            <div className="text-[var(--pc-text-muted)] mt-0.5">{originDescription}</div>
          </div>
          <span className="inline-flex items-center rounded-full px-2.5 py-0.5 text-[11px] font-medium bg-[var(--pc-surface-subtle)] text-[var(--pc-text-muted)] border border-[var(--pc-border)] shrink-0">
            Drop origin
          </span>
        </div>
      )}
    </section>
  );
}
