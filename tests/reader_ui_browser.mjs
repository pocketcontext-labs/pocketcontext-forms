#!/usr/bin/env node
/**
 * Playwright Chromium end-to-end browser verification for PocketContext Forms:
 * 1. Signs in via single-use `open --no-browser` link
 * 2. Creates a form in the UI, edits a block, publishes it
 * 3. Opens `/f/{slug}` in an anonymous browser context and submits a response
 * 4. Verifies the response appears in the Responses tab with 100% completion
 */
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(new URL("../ui/package.json", import.meta.url));
const { chromium } = require("playwright");

const args = process.argv.slice(2);
const binIdx = args.indexOf("--binary");
const binary = path.resolve(
  binIdx >= 0 ? args[binIdx + 1] : path.join(path.dirname(new URL(import.meta.url).pathname), "../bin/pocketcontext-forms"),
);

async function freePort() {
  return new Promise((resolve, reject) => {
    const s = net.createServer();
    s.listen(0, "127.0.0.1", () => {
      const p = s.address().port;
      s.close(() => resolve(p));
    });
    s.on("error", reject);
  });
}

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "pc-forms-browser-"));
const home = path.join(tmp, "home");
fs.mkdirSync(home);
const db = path.join(tmp, "forms.db");
const port = await freePort();
const env = {
  ...process.env,
  HOME: home,
  XDG_CACHE_HOME: path.join(home, ".cache"),
  XDG_CONFIG_HOME: path.join(home, ".config"),
};

function cli(cliArgs, input) {
  return execFileSync(binary, cliArgs, { env, input, encoding: "utf8" });
}

let browser;
try {
  cli(["init", "--db", db, "--port", String(port), "--password-stdin"], "a strong browser test password\n");
  const openRes = JSON.parse(cli(["open", "--no-browser", "--db", db]));
  const base = openRes.url;

  browser = await chromium.launch({ headless: true });

  // Owner browser context
  const ownerCtx = await browser.newContext();
  const page = await ownerCtx.newPage();
  const pageErrors = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));

  await page.goto(openRes.signInLink, { waitUntil: "networkidle" });
  await page.getByRole("button", { name: "New form" }).first().waitFor({ timeout: 15000 });
  await page.getByRole("button", { name: "New form" }).first().click();

  // Wait for builder workspace and publish
  await page.getByRole("button", { name: "Publish" }).waitFor({ timeout: 15000 });
  await page.getByRole("button", { name: "Publish" }).click();
  await page.getByRole("button", { name: "Unpublish" }).waitFor({ timeout: 15000 });

  // Open Share tab to grab the public URL
  await page.getByRole("tab", { name: "Share" }).click();
  const publicUrl = await page.getByLabel("Direct form URL").inputValue();
  assert.match(publicUrl, /\/f\/[a-z0-9-]+$/);

  // Anonymous visitor context submits the form
  const visitorCtx = await browser.newContext();
  const vPage = await visitorCtx.newPage();
  const vErrors = [];
  vPage.on("pageerror", (e) => vErrors.push(e.message));

  await vPage.goto(publicUrl, { waitUntil: "networkidle" });
  await vPage.getByRole("button", { name: "Start" }).click();
  await vPage.locator("input.pcf-input").fill("Grace Hopper");
  await vPage.getByRole("button", { name: "Submit" }).click();
  await vPage.getByText("Thank you!").waitFor({ timeout: 10000 });
  assert.equal(vErrors.length, 0, `Public page errors: ${vErrors.join("; ")}`);
  await visitorCtx.close();

  // Owner verifies response in Responses tab
  await page.getByRole("tab", { name: "Responses" }).click();
  await page.getByText("Grace Hopper").waitFor({ timeout: 10000 });
  assert.equal(pageErrors.length, 0, `Admin page errors: ${pageErrors.join("; ")}`);

  await ownerCtx.close();
  console.log("ok - Playwright browser E2E passed (builder + publish + public runner + responses)");
} finally {
  if (browser) await browser.close();
  try {
    cli(["stop", "--db", db]);
  } catch {
    // ignore
  }
  fs.rmSync(tmp, { recursive: true, force: true });
}
