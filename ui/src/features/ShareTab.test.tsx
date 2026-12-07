import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { ShareTab } from "./ShareTab";
import type { FormRecord } from "../forms/types";

afterEach(cleanup);

function makeForm(overrides: Partial<FormRecord> = {}): FormRecord {
  return {
    id: "frm000000000001",
    title: "Feedback Survey",
    slug: "feedback-survey",
    status: "published",
    theme: "paper",
    logo_asset_id: "",
    logo_url: "",
    settings: { showProgress: true, allowEmbed: true },
    revision: 1,
    published_at: "2026-12-07T00:00:00Z",
    archived_at: "",
    created: "2026-12-07T00:00:00Z",
    updated: "2026-12-07T00:00:00Z",
    ...overrides,
  };
}

describe("ShareTab", () => {
  it("generates an ?embed=1 iframe snippet and documents resize postMessage", () => {
    render(<ShareTab form={makeForm()} onPublish={vi.fn()} />);
    const snippet = screen.getByLabelText("Iframe embed snippet") as HTMLTextAreaElement;
    expect(snippet.value).toContain("/f/feedback-survey?embed=1");
    expect(snippet.value).toContain("height:520px");
    expect(snippet.value).not.toContain("allowtransparency");
    expect(screen.getByText(/pocketcontext-forms:resize/)).toBeInTheDocument();
  });

  it("includes transparent iframe attributes when customTheme.bg is transparent", () => {
    render(
      <ShareTab
        form={makeForm({
          settings: {
            showProgress: true,
            allowEmbed: true,
            customTheme: { bg: "transparent", accent: "#2563eb" },
          },
        })}
        onPublish={vi.fn()}
      />,
    );
    const snippet = screen.getByLabelText("Iframe embed snippet") as HTMLTextAreaElement;
    expect(snippet.value).toContain("/f/feedback-survey?embed=1");
    expect(snippet.value).toContain('allowtransparency="true"');
    expect(snippet.value).toContain("background:transparent");
  });
});
