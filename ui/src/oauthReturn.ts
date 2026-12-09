// OAuth consent sends a signed-out browser to `#/signin?next=` to sign in and
// return to `/oauth/authorize?<query>`. The path is fixed: only the query
// (validated again by the consent endpoint) can vary.
const signinPrefix = "#/signin?next=";
const oauthTargetMaxLength = 16384;
const returnKey = "pocketcontext.forms.login_return";
const dropReturnKey = "pocketcontext.forms.drop_return";
const returnLifetimeMs = 15 * 60 * 1000;
const dropReturnLifetimeMs = 5 * 60 * 1000;

/** Accepts only `/oauth/authorize?<query>` on this origin. */
export function safeOAuthTarget(raw: unknown): string | null {
  if (typeof raw !== "string" || raw.length > oauthTargetMaxLength) return null;
  if (!/^\/oauth\/authorize\?[^\s\\#]+$/.test(raw)) return null;
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(raw)) return null;
  try {
    const url = new URL(raw, location.origin);
    return url.origin === location.origin &&
      url.pathname === "/oauth/authorize" &&
      url.pathname + url.search === raw
      ? raw
      : null;
  } catch {
    return null;
  }
}

export const isSigninHash = (hash: string): boolean =>
  /^#\/signin(?:\?|$)/.test(hash);

export const isConnectHash = (hash: string): boolean =>
  /^#\/connect(?:\?|$)/.test(hash);

export function isDropCallbackHash(hash: string): boolean {
  if (!hash.startsWith("#") || hash.startsWith("#/")) return false;
  const params = new URLSearchParams(hash.slice(1));
  return Boolean(params.get("code") && params.get("state"));
}

/** The validated return target of a `#/signin?next=` address. */
export function oauthTargetFromHash(hash: string): string | null {
  const match = /^#\/signin\?(.*)$/.exec(hash);
  if (!match) return null;
  const next = new URLSearchParams(match[1]).getAll("next");
  return next.length === 1 ? safeOAuthTarget(next[0]) : null;
}

const signinHash = (target: string) =>
  signinPrefix + encodeURIComponent(target);

/** Seam for tests: jsdom cannot perform real location.replace navigation. */
export const browserNavigation = {
  replace: (target: string) => location.replace(target),
};

export function clearLoginReturn(): void {
  try {
    localStorage.removeItem(returnKey);
  } catch {
    // Optional storage.
  }
}

/** The normalized sign-in route to remember, or null for any other address. */
export function loginReturnHash(hash: string): string | null {
  const target = isSigninHash(hash) ? oauthTargetFromHash(hash) : null;
  return target ? signinHash(target) : null;
}

export function rememberLoginReturn(hash: string): void {
  const normalized = loginReturnHash(hash);
  if (!normalized) {
    clearLoginReturn();
    return;
  }
  try {
    localStorage.setItem(
      returnKey,
      JSON.stringify({ hash: normalized, expires: Date.now() + returnLifetimeMs }),
    );
  } catch {
    // Optional storage: sign-in still works and lands on Home.
  }
}

function isStoredSignin(hash: string): boolean {
  const target = oauthTargetFromHash(hash);
  return target !== null && hash === signinHash(target);
}

/** Returns a validated sign-in route at most once; the stored value is always cleared. */
export function takeLoginReturn(): string | null {
  let raw: string | null = null;
  try {
    raw = localStorage.getItem(returnKey);
  } catch {
    return null;
  }
  clearLoginReturn();
  if (!raw) return null;
  try {
    const { hash, expires } = JSON.parse(raw) as {
      hash?: unknown;
      expires?: unknown;
    };
    const now = Date.now();
    return typeof hash === "string" &&
      isStoredSignin(hash) &&
      typeof expires === "number" &&
      expires > now &&
      expires <= now + returnLifetimeMs
      ? hash
      : null;
  } catch {
    return null;
  }
}

export function rememberDropReturn(hash = location.hash): void {
  if (!hash.startsWith("#/")) return;
  try {
    sessionStorage.setItem(
      dropReturnKey,
      JSON.stringify({ hash, expires: Date.now() + dropReturnLifetimeMs }),
    );
  } catch {
    // Sign-in can still return to the workspace root without session storage.
  }
}

export function takeDropReturn(): string {
  try {
    const saved = sessionStorage.getItem(dropReturnKey);
    sessionStorage.removeItem(dropReturnKey);
    if (!saved) return "";
    const target = JSON.parse(saved) as { hash?: unknown; expires?: unknown };
    if (
      typeof target.hash === "string" &&
      target.hash.startsWith("#/") &&
      typeof target.expires === "number" &&
      target.expires > Date.now()
    ) {
      return target.hash;
    }
  } catch {
    // Missing or malformed return target falls back to workspace root.
  }
  return "";
}
