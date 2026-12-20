import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AllResponsesView } from "./AllResponsesView";
import { api } from "../api";
import type { FormRecord, ResponseRecord } from "../forms/types";

beforeAll(() => {
  if (typeof Element !== "undefined" && !Element.prototype.getAnimations) {
    Element.prototype.getAnimations = () => [];
  }
  if (typeof globalThis.CSS === "undefined") {
    (globalThis as unknown as { CSS: { supports: () => boolean } }).CSS = { supports: () => false };
  } else if (typeof globalThis.CSS.supports !== "function") {
    (globalThis.CSS as unknown as { supports: () => boolean }).supports = () => false;
  }
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const sampleForm: FormRecord = {
  id: "frm000000000001",
  title: "Contact PocketContext",
  slug: "contact-pocketcontext",
  status: "published",
  theme: "paper",
  logo_asset_id: "",
  logo_url: "",
  settings: { showProgress: true, allowEmbed: true },
  revision: 1,
  published_at: "2026-12-18T10:00:00Z",
  archived_at: "",
  created: "2026-12-18T10:00:00Z",
  updated: "2026-12-18T10:00:00Z",
};

const sampleResponse: ResponseRecord = {
  id: "rsp000000000001",
  form_id: sampleForm.id,
  form_title: sampleForm.title,
  form_slug: sampleForm.slug,
  status: "completed",
  last_block_id: "blk1",
  answers: { blk1: "Ruslan Khalus" },
  fields: [{ block_id: "blk1", title: "What is your name?", type: "short_text", value: "Ruslan Khalus" }],
  started_at: "2026-12-18T11:06:00Z",
  completed_at: "2026-12-18T11:06:00Z",
  archived_at: "",
  created: "2026-12-18T11:06:00Z",
  updated: "2026-12-18T11:06:00Z",
};

describe("AllResponsesView archive dialog layout", () => {
  it("mounts detail dialog and archive confirmation outside space-y-* wrappers without redundant space-y-* classes", async () => {
    vi.spyOn(api, "readResponses").mockResolvedValue({
      responses: [sampleResponse],
      total: 1,
      limit: 25,
      offset: 0,
      stats: { started: 1, completed: 1, unfinished: 0, completion_rate: 100 },
    });

    render(
      <AllResponsesView
        forms={[sampleForm]}
        onOpenForm={vi.fn()}
        onChanged={vi.fn()}
      />,
    );

    const rows = await screen.findAllByText("Ruslan Khalus");
    fireEvent.click(rows[0]);

    const detailDialog = await screen.findByRole("dialog");
    expect(detailDialog.className).not.toMatch(/\bspace-y-/);
    expect(detailDialog.closest('[class*="space-y-"]')).toBeNull();

    const archiveButton = screen.getByRole("button", { name: "Archive" });
    fireEvent.click(archiveButton);

    const confirmDialog = await screen.findByRole("alertdialog");
    await waitFor(() => {
      expect(confirmDialog).toBeVisible();
    });
    expect(confirmDialog.className).not.toMatch(/\bspace-y-/);
    expect(confirmDialog.closest('[class*="space-y-"]')).toBeNull();
    expect(detailDialog.closest('[class*="space-y-"]')).toBeNull();
  });
});
