export type FormTab = "build" | "settings" | "share" | "responses";

export type AppRoute =
  | { kind: "home" }
  | { kind: "responses" }
  | { kind: "connect" }
  | { kind: "form"; formId: string; tab: FormTab };

const FORM_TABS: readonly FormTab[] = ["build", "settings", "share", "responses"];

function isFormTab(value: string): value is FormTab {
  return (FORM_TABS as readonly string[]).includes(value);
}

export function parseRoute(hash: string): AppRoute {
  const clean = hash.replace(/^#\/?/, "").split("?")[0].replace(/\/+$/, "");
  if (!clean) return { kind: "home" };
  if (clean === "responses") return { kind: "responses" };
  if (clean === "connect") return { kind: "connect" };
  const parts = clean.split("/");
  if (parts[0] === "forms" && parts[1] && /^[A-Za-z0-9_-]{1,64}$/.test(parts[1])) {
    const tab = parts[2] && isFormTab(parts[2]) ? parts[2] : "build";
    return { kind: "form", formId: parts[1], tab };
  }
  return { kind: "home" };
}

export function routeToHash(route: AppRoute): string {
  if (route.kind === "responses") return "#/responses";
  if (route.kind === "connect") return "#/connect";
  if (route.kind === "form") {
    return route.tab === "build"
      ? `#/forms/${encodeURIComponent(route.formId)}`
      : `#/forms/${encodeURIComponent(route.formId)}/${route.tab}`;
  }
  return "#/";
}
