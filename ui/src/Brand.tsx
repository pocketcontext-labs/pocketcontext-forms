export default function Brand({ compact = false }: { compact?: boolean }) {
  return (
    <div className="inline-flex items-center gap-2.5 select-none">
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 32 32"
        width="28"
        height="28"
        aria-hidden="true"
        className="shrink-0"
      >
        <rect
          x="2"
          y="2"
          width="28"
          height="28"
          rx="8"
          fill="var(--pc-accent)"
        />
        <rect x="8" y="9" width="16" height="2.8" rx="1.4" fill="var(--pc-accent-text)" />
        <rect x="8" y="14.6" width="11" height="2.8" rx="1.4" fill="var(--pc-accent-text)" opacity="0.85" />
        <rect x="8" y="20.2" width="7" height="2.8" rx="1.4" fill="var(--pc-accent-text)" opacity="0.7" />
        <circle cx="22" cy="21.6" r="2.2" fill="var(--pc-accent-text)" />
      </svg>
      {!compact && (
        <div className="leading-tight">
          <div className="text-sm font-semibold tracking-tight">PocketContext</div>
          <div className="text-[11px] font-semibold uppercase tracking-[0.16em] text-[var(--pc-accent)]">
            Forms
          </div>
        </div>
      )}
    </div>
  );
}
