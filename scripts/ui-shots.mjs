#!/usr/bin/env node
// 通过 Chrome DevTools Protocol 对 mirave serve 面板截图并测量浏览器 JS 堆。
// 用法：先启动 chromium --headless --remote-debugging-port=9333 --user-data-dir=...，
// 再运行：node scripts/ui-shots.mjs <panel-url> <out-dir> [宽] [高]
// 示例：node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1000
// Xray 模式（只有总览/流量两个 tab）：SHOT_PREFIX=xray- node scripts/ui-shots.mjs ...
import fs from "node:fs";
import path from "node:path";

const HOST = process.env.CDP_HOST || "http://127.0.0.1:9333";
const [, , panelURL, outDir, widthArg, heightArg] = process.argv;
if (!panelURL || !outDir) {
  console.error("usage: node scripts/ui-shots.mjs <panel-url> <out-dir> [width] [height]");
  process.exit(64);
}
const width = Number(widthArg || 1440);
const height = Number(heightArg || 1000);
fs.mkdirSync(outDir, { recursive: true });

const version = await (await fetch(`${HOST}/json/version`)).json();
const ws = new WebSocket(version.webSocketDebuggerUrl);
await new Promise((resolve, reject) => {
  ws.onopen = resolve;
  ws.onerror = reject;
});
let seq = 0;
const pending = new Map();
ws.onmessage = (ev) => {
  const msg = JSON.parse(ev.data);
  if (msg.id && pending.has(msg.id)) {
    pending.get(msg.id)(msg);
    pending.delete(msg.id);
  }
};
const send = (method, params = {}, sessionId) =>
  new Promise((resolve, reject) => {
    const id = ++seq;
    pending.set(id, (msg) =>
      msg.error ? reject(new Error(`${method}: ${JSON.stringify(msg.error)}`)) : resolve(msg.result)
    );
    ws.send(JSON.stringify({ id, method, params, sessionId }));
  });

const { targetId } = await send("Target.createTarget", { url: "about:blank" });
const { sessionId } = await send("Target.attachToTarget", { targetId, flatten: true });
await send("Page.enable", {}, sessionId);
await send("Runtime.enable", {}, sessionId);
await send(
  "Emulation.setDeviceMetricsOverride",
  { width, height, deviceScaleFactor: 1, mobile: false },
  sessionId
);
await send("Page.navigate", { url: panelURL }, sessionId);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
await sleep(1200);
const locale = process.env.WEB_LOCALE;
if (locale) {
  await send(
    "Runtime.evaluate",
    { expression: `localStorage.setItem("mirage.locale", ${JSON.stringify(locale)})` },
    sessionId
  );
}
const theme = process.env.SHOT_THEME;
if (theme) {
  await send(
    "Runtime.evaluate",
    { expression: `localStorage.setItem("mirage.theme", ${JSON.stringify(theme)})` },
    sessionId
  );
}
const accent = process.env.SHOT_ACCENT;
if (accent) {
  await send(
    "Runtime.evaluate",
    { expression: `localStorage.setItem("mirage.accent", ${JSON.stringify(accent)})` },
    sessionId
  );
}
if (locale || theme || accent) {
  await send("Page.reload", {}, sessionId);
}
await sleep(4000);

const evalValue = async (expression) => {
  const r = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true }, sessionId);
  if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
  return r.result?.value;
};
const prefix = process.env.SHOT_PREFIX || "panel-";
const shoot = async (name) => {
  const heap = await send("Runtime.getHeapUsage", {}, sessionId);
  const shot = await send("Page.captureScreenshot", { format: "png", fromSurface: true }, sessionId);
  const file = path.join(outDir, name);
  fs.writeFileSync(file, Buffer.from(shot.data, "base64"));
  const rows = await evalValue("document.querySelectorAll('tbody tr').length");
  console.log(`${file}: ${(heap.usedSize / 1024).toFixed(0)} KiB JS heap, ${rows} rendered rows`);
};
await shoot(`${prefix}overview.png`);

const img = await evalValue(
  "JSON.stringify([...document.querySelectorAll('[role=tab]')].map(b => b.textContent.trim()))"
);
console.log("tabs:", img);
const tabs = ["connections", "traffic", "proxies", "subscriptions", "rules", "logs", "config", "settings"];
for (const id of tabs) {
  const ok = await evalValue(`(() => {
    const b = document.querySelector('#tab-${id}');
    if (!b) return false; b.click(); return true;
  })()`);
  if (!ok) {
    console.error("tab not found:", id);
    process.exitCode = 1;
    continue;
  }
  await sleep(1500);
  await shoot(`${prefix}${id}.png`);
}
if (process.env.SHOT_DIALOG === "import") {
  const clicked = await evalValue(`(() => {
    const tab = document.querySelector('#tab-settings');
    if (tab) tab.click();
    return !!tab;
  })()`);
  await sleep(900);
  const opened = await evalValue(`(() => {
    const b = [...document.querySelectorAll('button')].find((x) => x.textContent.includes("导入备份"));
    if (!b) return false; b.click(); return true;
  })()`);
  if (clicked && opened) {
    await sleep(800);
    await shoot(`${prefix}settings-import.png`);
  } else {
    console.error("import dialog not opened", { clicked, opened });
    process.exitCode = 1;
  }
}
await send("Target.closeTarget", { targetId });
ws.close();
