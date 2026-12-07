import { describe, expect, it } from "vitest";
import {
  cleanCustomTheme,
  customThemeToCSSVars,
  formatAnswerDisplay,
  isValidHexColor,
  validateAnswerClient,
  type BlockRecord,
} from "./types";

function makeBlock(overrides: Partial<BlockRecord>): BlockRecord {
  return {
    id: "blk000000000001",
    position: 0,
    type: "short_text",
    title: "Question",
    description: "",
    required: false,
    image_url: "",
    options: {},
    ...overrides,
  };
}

describe("validateAnswerClient", () => {
  it("enforces required questions", () => {
    const b = makeBlock({ required: true });
    expect(validateAnswerClient(b, "")).toMatch(/required/i);
    expect(validateAnswerClient(b, "Ada")).toBeNull();
  });

  it("validates email shape", () => {
    const b = makeBlock({ type: "email", required: true });
    expect(validateAnswerClient(b, "not-an-email")).toMatch(/email/i);
    expect(validateAnswerClient(b, "ada@example.test")).toBeNull();
  });

  it("formats booleans and arrays cleanly", () => {
    expect(formatAnswerDisplay(true)).toBe("Yes");
    expect(formatAnswerDisplay(false)).toBe("No");
    expect(formatAnswerDisplay(["A", "B"])).toBe("A, B");
    expect(formatAnswerDisplay(undefined)).toBe("—");
  });

  it("validates and maps customTheme to CSS custom properties", () => {
    expect(isValidHexColor("#2563EB")).toBe(true);
    expect(isValidHexColor("#fff")).toBe(false);
    expect(isValidHexColor("transparent")).toBe(false);

    expect(cleanCustomTheme({})).toBeUndefined();
    expect(
      cleanCustomTheme({
        bg: "TRANSPARENT",
        accent: "#2563EB",
        text: "transparent",
        font: "plex",
        radius: "sm",
      }),
    ).toEqual({
      bg: "transparent",
      accent: "#2563eb",
      font: "plex",
      radius: "sm",
    });

    const vars = customThemeToCSSVars({
      bg: "#F8FAFC",
      accent: "#0F766E",
      font: "plex",
      radius: "lg",
    });
    expect(vars?.["--f-bg"]).toBe("#f8fafc");
    expect(vars?.["--f-accent"]).toBe("#0f766e");
    expect(vars?.["--f-font"]).toContain("IBM Plex Sans");
    expect(vars?.["--f-radius"]).toBe("16px");
  });
});
