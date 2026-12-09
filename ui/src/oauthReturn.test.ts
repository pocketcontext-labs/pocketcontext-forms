import { beforeEach, describe, expect, it } from "vitest";
import {
  clearLoginReturn,
  isConnectHash,
  isDropCallbackHash,
  isSigninHash,
  loginReturnHash,
  oauthTargetFromHash,
  rememberDropReturn,
  rememberLoginReturn,
  safeOAuthTarget,
  takeDropReturn,
  takeLoginReturn,
} from "./oauthReturn";

const target = "/oauth/authorize?client_id=abc&state=x%2By";
const validHash = "#/signin?next=" + encodeURIComponent(target);

describe("oauthReturn", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
  });

  it("accepts valid same-origin /oauth/authorize targets", () => {
    expect(safeOAuthTarget(target)).toBe(target);
    expect(oauthTargetFromHash(validHash)).toBe(target);
    expect(isSigninHash(validHash)).toBe(true);
    expect(isConnectHash("#/connect")).toBe(true);
  });

  it.each([
    ["no query", "/oauth/authorize"],
    ["empty query", "/oauth/authorize?"],
    ["other path", "/oauth/connections?x=1"],
    ["protocol relative", "//evil.example/oauth/authorize?x=1"],
    ["absolute", "https://evil.example/oauth/authorize?x=1"],
    ["backslash", "/\\evil.example/oauth/authorize?x=1"],
    ["dot segments", "/oauth/../oauth/authorize?x=1"],
    ["fragment", "/oauth/authorize?x=1#y"],
    ["control char", "/oauth/authorize?x=\n"],
    ["oversized", "/oauth/authorize?" + "x".repeat(16384)],
  ])("rejects unsafe target: %s", (_label, bad) => {
    expect(safeOAuthTarget(bad)).toBeNull();
    expect(oauthTargetFromHash("#/signin?next=" + encodeURIComponent(bad))).toBeNull();
  });

  it("remembers and consumes a valid login return hash once", () => {
    expect(loginReturnHash(validHash)).toBe(validHash);
    rememberLoginReturn(validHash);
    expect(takeLoginReturn()).toBe(validHash);
    expect(takeLoginReturn()).toBeNull();
  });

  it("clears stored login return when remembering a non-signin hash", () => {
    rememberLoginReturn(validHash);
    rememberLoginReturn("#/connect");
    expect(takeLoginReturn()).toBeNull();
    clearLoginReturn();
  });

  it("remembers and consumes Drop sign-in return hash", () => {
    rememberDropReturn(validHash);
    expect(takeDropReturn()).toBe(validHash);
    expect(takeDropReturn()).toBe("");
  });

  it("detects Drop SSO callback fragment hashes", () => {
    expect(isDropCallbackHash("#code=abc&state=xyz")).toBe(true);
    expect(isDropCallbackHash("#state=xyz&code=abc&extra=1")).toBe(true);
    expect(isDropCallbackHash("#code=abc")).toBe(false);
    expect(isDropCallbackHash("#/forms/123")).toBe(false);
    expect(isDropCallbackHash("#/signin?next=%2Foauth%2Fauthorize%3Fa%3D1")).toBe(false);
    expect(isDropCallbackHash("")).toBe(false);
  });
});
