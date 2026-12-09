import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, waitFor } from "@testing-library/react";
import App from "./App";
import { api, pb } from "./api";
import { rememberDropReturn } from "./oauthReturn";

function makeValidJwt(): string {
  const header = btoa(JSON.stringify({ alg: "HS256", typ: "JWT" }));
  const payload = btoa(
    JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 3600 }),
  );
  return `${header}.${payload}.sig`;
}

describe("App already-authenticated Drop SSO callback cleanup", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    window.history.replaceState(null, "", "/");
    pb.authStore.save(makeValidJwt(), {
      id: "owner-1",
      collectionId: "_pb_users_auth_",
      collectionName: "users",
    });
    vi.spyOn(api, "refreshSession").mockResolvedValue();
    vi.spyOn(api, "readDashboard").mockResolvedValue({
      summary: {
        forms_count: 0,
        published_count: 0,
        started_count: 0,
        completed_count: 0,
        unfinished_count: 0,
        completion_rate: 0,
      },
      forms: [],
      custom_domain: "",
    });
    vi.spyOn(api, "connection").mockResolvedValue({ kind: "local" });
    vi.spyOn(api, "readResponses").mockResolvedValue({
      responses: [],
      total: 0,
      limit: 25,
      offset: 0,
      stats: {
        started: 0,
        completed: 0,
        unfinished: 0,
        completion_rate: 0,
      },
    });
  });

  afterEach(() => {
    cleanup();
    pb.authStore.clear();
    vi.restoreAllMocks();
    window.history.replaceState(null, "", "/");
  });

  it("strips #code and #state on initial mount to #/ when no Drop return hash is stored", async () => {
    window.history.replaceState(null, "", "/#code=stale-code&state=stale-state");
    const loginDropSpy = vi.spyOn(api, "loginWithDrop").mockResolvedValue();

    render(<App />);

    await waitFor(() => {
      expect(window.location.hash).toBe("#/");
    });
    expect(loginDropSpy).not.toHaveBeenCalled();
  });

  it("restores saved Drop return hash on initial mount when already signed in", async () => {
    rememberDropReturn("#/responses");
    window.history.replaceState(null, "", "/#code=stale-code&state=stale-state");

    render(<App />);

    await waitFor(() => {
      expect(window.location.hash).toBe("#/responses");
    });
  });

  it("strips #code and #state on hashchange while already signed in", async () => {
    render(<App />);

    await waitFor(() => {
      expect(api.readDashboard).toHaveBeenCalled();
    });

    rememberDropReturn("#/connect");
    act(() => {
      window.location.hash = "#code=later-code&state=later-state";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });

    await waitFor(() => {
      expect(window.location.hash).toBe("#/connect");
    });

    act(() => {
      window.location.hash = "#code=another-code&state=another-state";
      window.dispatchEvent(new HashChangeEvent("hashchange"));
    });

    await waitFor(() => {
      expect(window.location.hash).toBe("#/");
    });
  });
});
