import { describe, expect, it } from "vitest";
import { parseRoute, routeToHash } from "./routes";

describe("routes", () => {
  it("parses home, connect, form, and form tab hashes", () => {
    expect(parseRoute("")).toEqual({ kind: "home" });
    expect(parseRoute("#/")).toEqual({ kind: "home" });
    expect(parseRoute("#/responses")).toEqual({ kind: "responses" });
    expect(parseRoute("#/connect")).toEqual({ kind: "connect" });
    expect(parseRoute("#/forms/abc123")).toEqual({
      kind: "form",
      formId: "abc123",
      tab: "build",
    });
    expect(parseRoute("#/forms/abc123/responses")).toEqual({
      kind: "form",
      formId: "abc123",
      tab: "responses",
    });
    expect(parseRoute("#/forms/abc123/unknown")).toEqual({
      kind: "form",
      formId: "abc123",
      tab: "build",
    });
  });

  it("serializes routes back to canonical hashes", () => {
    expect(routeToHash({ kind: "home" })).toBe("#/");
    expect(routeToHash({ kind: "connect" })).toBe("#/connect");
    expect(routeToHash({ kind: "form", formId: "abc123", tab: "build" })).toBe(
      "#/forms/abc123",
    );
    expect(routeToHash({ kind: "form", formId: "abc123", tab: "share" })).toBe(
      "#/forms/abc123/share",
    );
  });
});
