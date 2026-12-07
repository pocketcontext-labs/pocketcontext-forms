import { afterEach, describe, expect, it, vi } from "vitest";
import { render, waitFor } from "@testing-library/react";
import SignIn from "./SignIn";
import { api } from "./api";

afterEach(() => {
  vi.restoreAllMocks();
  window.history.replaceState(null, "", "/");
});

describe("SignIn Drop SSO fragment callback", () => {
  it("redeems #code and #state from URL fragment when Drop sign-in is enabled", async () => {
    window.history.replaceState(null, "", "/#code=drop-code-123&state=drop-state-456");
    vi.spyOn(api, "loginMode").mockResolvedValue({
      mode: "email-code",
      identitySignIn: true,
    });
    const dropSpy = vi.spyOn(api, "loginWithDrop").mockResolvedValue();

    render(<SignIn />);

    await waitFor(() => {
      expect(dropSpy).toHaveBeenCalledTimes(1);
      expect(dropSpy).toHaveBeenCalledWith("drop-code-123", "drop-state-456");
    });
    expect(window.location.hash).toBe("");
  });
});
