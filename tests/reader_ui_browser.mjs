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
import http from "node:http";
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
let embedHostServer;
try {
  cli(["init", "--db", db, "--port", String(port), "--password-stdin"], "a strong browser test password\n");
  const openRes = JSON.parse(cli(["open", "--no-browser", "--db", db]));
  const base = openRes.url;

  browser = await chromium.launch({ headless: true });

  // Owner browser context
  const ownerCtx = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const page = await ownerCtx.newPage();
  const pageErrors = [];
  const adminCspViolations = [];
  page.on("pageerror", (e) => pageErrors.push(e.message));
  await page.addInitScript(() => {
    window.__cspViolations = [];
    document.addEventListener("securitypolicyviolation", (e) => {
      window.__cspViolations.push(`${e.violatedDirective}: ${e.blockedURI}`);
    });
  });

  await page.goto(openRes.signInLink, { waitUntil: "networkidle" });
  await page.getByRole("button", { name: "New form" }).first().waitFor({ timeout: 15000 });
  await page.getByRole("button", { name: "New form" }).first().click();

  // Configure custom appearance in Settings tab and verify live preview updates.
  await page.getByRole("button", { name: "Publish" }).waitFor({ timeout: 15000 });
  await page.getByRole("tab", { name: "Settings" }).click();
  await page.locator("#custom-color-bg").fill("#f2f6fa");
  await page.locator("#custom-color-accent").fill("#1d4ed8");
  await page.getByLabel("Custom font").selectOption("plex");
  await page.getByRole("radio", { name: "Soft" }).click();
  // Wait for autosave to complete
  await page.getByText("All changes saved").waitFor({ timeout: 10000 });

  // Verify live preview in Build tab applies custom CSS variables
  await page.getByRole("tab", { name: "Build" }).click();
  const previewVars = await page.locator(".pcf-runner").first().evaluate((el) => {
    const cs = getComputedStyle(el);
    return {
      bg: cs.backgroundColor,
      font: cs.fontFamily,
      radius: cs.getPropertyValue("--f-radius").trim(),
    };
  });
  assert.equal(previewVars.bg, "rgb(242, 246, 250)", `unexpected preview bg: ${previewVars.bg}`);
  assert.match(previewVars.font, /IBM Plex Sans/i);
  assert.equal(previewVars.radius, "16px");

  // Publish
  await page.getByRole("button", { name: "Publish" }).click();
  await page.getByRole("button", { name: "Unpublish" }).waitFor({ timeout: 15000 });

  // Open Share tab to grab the public URL and verify ?embed=1 snippet
  await page.getByRole("tab", { name: "Share" }).click();
  const publicUrl = await page.getByLabel("Direct form URL").inputValue();
  assert.match(publicUrl, /\/f\/[a-z0-9-]+$/);
  const embedSnippet = await page.getByLabel("Iframe embed snippet").inputValue();
  assert.match(embedSnippet, /\?embed=1/);

  const adminCsp = await page.evaluate(() => window.__cspViolations || []);
  adminCspViolations.push(...adminCsp);
  assert.equal(adminCspViolations.length, 0, `Admin CSP violations: ${adminCspViolations.join("; ")}`);

  // Anonymous visitor context: verify direct /f/{slug}?embed=1 styling, theme.css, and zero CSP violations
  const visitorCtx = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  const vPage = await visitorCtx.newPage();
  const vErrors = [];
  const vConsoleErrors = [];
  vPage.on("pageerror", (e) => vErrors.push(e.message));
  vPage.on("console", (msg) => {
    if (msg.type() === "error") vConsoleErrors.push(msg.text());
  });
  await vPage.addInitScript(() => {
    window.__cspViolations = [];
    document.addEventListener("securitypolicyviolation", (e) => {
      window.__cspViolations.push(`${e.violatedDirective}: ${e.blockedURI}`);
    });
  });

  await vPage.goto(`${publicUrl}?embed=1`, { waitUntil: "networkidle" });
  const pubStyle = await vPage.evaluate(() => {
    const bodyCS = getComputedStyle(document.body);
    const runner = document.querySelector(".pcf-runner");
    const runnerCS = runner ? getComputedStyle(runner) : null;
    return {
      bodyBg: bodyCS.backgroundColor,
      runnerBg: runnerCS?.backgroundColor,
      font: runnerCS?.fontFamily,
      hasEmbedClass: runner?.classList.contains("pcf-runner--embed"),
      cspViolations: window.__cspViolations || [],
    };
  });
  assert.equal(pubStyle.bodyBg, "rgb(242, 246, 250)");
  assert.equal(pubStyle.runnerBg, "rgb(242, 246, 250)");
  assert.match(pubStyle.font || "", /IBM Plex Sans/i);
  assert.equal(pubStyle.hasEmbedClass, true);
  assert.equal(pubStyle.cspViolations.length, 0, `Public CSP violations: ${pubStyle.cspViolations.join("; ")}`);
  assert.equal(vErrors.length, 0, `Public page errors: ${vErrors.join("; ")}`);
  assert.equal(vConsoleErrors.length, 0, `Public console errors: ${vConsoleErrors.join("; ")}`);

  // Embed inside a synthetic host page and verify postMessage resize + full submission
  const hostPort = await freePort();
  embedHostServer = http.createServer((_req, res) => {
    res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
    res.end(`<!doctype html>
<html>
<body style="margin:0;padding:24px;background:#f2f6fa;">
  <iframe id="form-frame" src="${publicUrl}?embed=1" style="width:100%;height:520px;border:0;"></iframe>
  <script>
    window.__resizeEvents = [];
    window.addEventListener("message", function (ev) {
      if (ev.data && ev.data.type === "pocketcontext-forms:resize") {
        window.__resizeEvents.push(ev.data);
        document.getElementById("form-frame").style.height = ev.data.height + "px";
      }
    });
  </script>
</body>
</html>`);
  });
  await new Promise((resolve) => embedHostServer.listen(hostPort, "127.0.0.1", resolve));

  const hostPage = await visitorCtx.newPage();
  await hostPage.goto(`http://127.0.0.1:${hostPort}/`, { waitUntil: "networkidle" });
  const frame = hostPage.frameLocator("#form-frame");
  await frame.getByRole("button", { name: "Start" }).waitFor({ timeout: 10000 });
  await hostPage.waitForFunction(() => (window.__resizeEvents || []).length > 0, null, { timeout: 10000 });
  const resizeEvents = await hostPage.evaluate(() => window.__resizeEvents);
  assert.ok(resizeEvents.length > 0, "expected at least one pocketcontext-forms:resize event");
  const latestResize = resizeEvents[resizeEvents.length - 1];
  assert.ok(Number.isInteger(latestResize.height) && latestResize.height > 100, `unexpected resize height: ${JSON.stringify(resizeEvents)}`);

  await frame.getByRole("button", { name: "Start" }).click();
  await frame.locator("input.pcf-input").fill("Grace Hopper");
  // Wait past the default anti-spam minSubmitMs (1500ms) so the synthetic submission is not routed to Spam.
  await hostPage.waitForTimeout(1650);
  await frame.getByRole("button", { name: "Submit" }).click();
  await frame.getByText("Thank you!").waitFor({ timeout: 10000 });
  await visitorCtx.close();

  // Owner verifies response in Responses tab and archive confirmation dialog layout
  await page.getByRole("tab", { name: "Responses" }).click();
  const responseCell = page.getByRole("cell", { name: "Grace Hopper" });
  await responseCell.waitFor({ timeout: 10000 });
  await responseCell.click();
  const detailDialog = page.locator('[data-slot="dialog-content"]');
  await detailDialog.waitFor({ timeout: 5000 });
  const detailBefore = await detailDialog.boundingBox();
  assert.ok(detailBefore && detailBefore.y > 20, `expected centered response detail dialog, got ${JSON.stringify(detailBefore)}`);
  await detailDialog.getByRole("button", { name: "Archive" }).click();
  const confirmDialog = page.locator('[data-slot="alert-dialog-content"]');
  await confirmDialog.waitFor({ timeout: 5000 });
  const detailAfter = await detailDialog.boundingBox();
  const confirmBox = await confirmDialog.boundingBox();
  assert.ok(detailAfter && confirmBox, "expected both dialogs to have bounding boxes");
  assert.ok(
    Math.abs(detailAfter.y - detailBefore.y) < 2,
    `response detail dialog shifted when Archive opened: before=${detailBefore.y}, after=${detailAfter.y}`,
  );
  assert.ok(
    confirmBox.width < detailAfter.width,
    `expected confirmation dialog (${confirmBox.width}px) narrower than detail dialog (${detailAfter.width}px)`,
  );
  await confirmDialog.getByRole("button", { name: "Cancel" }).click();
  await detailDialog.getByRole("button", { name: "Close" }).first().click();
  assert.equal(pageErrors.length, 0, `Admin page errors: ${pageErrors.join("; ")}`);

  await ownerCtx.close();
  console.log("ok - Playwright browser E2E passed (custom theme + preview + iframe embed resize + public runner + responses)");
} finally {
  if (embedHostServer) embedHostServer.close();
  if (browser) await browser.close();
  try {
    cli(["stop", "--db", db]);
  } catch {
    // ignore
  }
  fs.rmSync(tmp, { recursive: true, force: true });
}
