import { describe, expect, it } from "vitest";
import { formatAnswerDisplay, validateAnswerClient, type BlockRecord } from "./types";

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
});
