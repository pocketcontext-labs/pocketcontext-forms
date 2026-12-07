import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from "../api";
import { ConnectView } from "./ConnectView";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ConnectView", () => {
  it("renders remote MCP URL, tools, connected apps, and desktop exceptions when MCP is enabled", async () => {
    vi.spyOn(api, "connectedApps").mockResolvedValue([
      { id: "grant-1", name: "Claude Desktop", created: 1733500000 },
    ]);
    vi.spyOn(api, "readSettings").mockResolvedValue({
      settings: {
        id: "set1",
        revision: 1,
        mcp_redirect_exceptions: [],
        updated: "2026-12-07T00:00:00Z",
      },
    });
    const updateSpy = vi
      .spyOn(api, "updateMCPRedirectExceptions")
      .mockResolvedValue({
        settings: {
          id: "set1",
          revision: 2,
          mcp_redirect_exceptions: [
            "cursor://anysphere.cursor-mcp/oauth/callback",
          ],
          updated: "2026-12-07T00:01:00Z",
        },
      });

    render(
      <ConnectView
        connection={{ kind: "mcp", url: "https://forms.example.test/mcp" }}
        onRetryConnection={() => {}}
      />,
    );

    expect(screen.getByText("https://forms.example.test/mcp")).toBeInTheDocument();
    expect(screen.getByText("forms_read")).toBeInTheDocument();
    expect(screen.getByText("forms_write")).toBeInTheDocument();
    expect(await screen.findByText("Claude Desktop")).toBeInTheDocument();

    const cursorSwitch = await screen.findByRole("switch", {
      name: "Allow Cursor desktop",
    });
    fireEvent.click(cursorSwitch);

    await waitFor(() => {
      expect(updateSpy).toHaveBeenCalledWith(
        ["cursor://anysphere.cursor-mcp/oauth/callback"],
        1,
      );
    });
  });

  it("renders local CLI skill and remote MCP enablement instructions when local", () => {
    render(
      <ConnectView
        connection={{ kind: "local" }}
        onRetryConnection={() => {}}
      />,
    );

    expect(
      screen.getByText("Connect a local coding agent (CLI & skill)"),
    ).toBeInTheDocument();
    expect(screen.getAllByText("./pocketcontext-forms skill").length).toBeGreaterThan(0);
    expect(
      screen.getByText(/serve --headless --domain forms\.example\.com --mcp/),
    ).toBeInTheDocument();
  });
});
