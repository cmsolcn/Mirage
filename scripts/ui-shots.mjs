#!/usr/bin/env node
// 通过 Chrome DevTools Protocol 对 mirage serve 面板截图并测量浏览器 JS 堆 / 横向溢出 / console 错误。
// 用法：先启动 chromium --headless --remote-debugging-port=9333 --user-data-dir=...，
// 再运行：node scripts/ui-shots.mjs <panel-url> <out-dir> [宽] [高]
// 示例：node scripts/ui-shots.mjs http://127.0.0.1:18099 docs/screenshots 1440 1100
//
// 环境变量：
//   CDP_HOST=http://127.0.0.1:9333    Chromium CDP 地址
//   WEB_LOCALE=zh|en                   界面语言（写入 localStorage 后重载）
//   SHOT_THEME=light|dark|auto         主题
//   SHOT_ACCENT=orange|blue|green|violet 强调色
//   SHOT_PREFIX=panel-                 文件名前缀
//   SHOT_ONLY=overview,traffic         只截指定 tab（逗号分隔；默认 9 个全部）
//   SHOT_OVERVIEW_HEIGHT=1320          总览单独使用的高度（默认同高度参数）
//   SHOT_MODE=login                    只截登录页（需 panel 启用 auth；输出 <prefix>login.png）
//   SHOT_DIALOG=import                 额外打开「导入备份」对话框并截图（zh）
//   SHOT_SEED=1                        通过 mock API 写入合成演示数据（订阅档案/审计/手动同步；仅合成 *.example.com）
//   SHOT_STRICT=1                      出现 console 错误或横向溢出时退出非零
// 说明：全部截图均使用 mock 内核 + 合成数据（*.example.com / 全零 UUID / 127.0.0.1），不含真实订阅或节点。
import fs from "node:fs";
import path from "node:path";

const HOST = process.env.CDP_HOST || "http://127.0.0.1:9333";
const [, , panelURL, outDir, widthArg, heightArg] = process.argv;
if (!panelURL || !outDir) {
  console.error("usage: node scripts/ui-shots.mjs <panel-url> <out-dir> [width] [height]");
  process.exit(64);
}
const width = Number(widthArg || 1440);
const height = Number(heightArg || 1100);
const mode = process.env.SHOT_MODE || "tabs";
const prefix = process.env.SHOT_PREFIX || "panel-";
const strict = process.env.SHOT_STRICT === "1";
const only = (process.env.SHOT_ONLY || "").split(",").map((s) => s.trim()).filter(Boolean);
fs.mkdirSync(outDir, { recursive: true });

const version = await (await fetch(`${HOST}/json/version`)).json();
const ws = new WebSocket(version.webSocketDebuggerUrl);
await new Promise((resolve, reject) => {
  ws.onopen = resolve;
  ws.onerror = reject;
});
let seq = 0;
const pending = new Map();
const consoleErrors = [];
ws.onmessage = (ev) => {
  const msg = JSON.parse(ev.data);
  if (msg.id && pending.has(msg.id)) {
    pending.get(msg.id)(msg);
    pending.delete(msg.id);
    return;
  }
  if (msg.method === "Runtime.consoleAPICalled" && (msg.params.type === "error" || msg.params.type === "warning")) {
    consoleErrors.push(msg.params.args.map((a) => a.value ?? a.description ?? "").join(" "));
  }
  if (msg.method === "Runtime.exceptionThrown") {
    consoleErrors.push("EXCEPTION " + (msg.params.exceptionDetails.exception?.description || msg.params.exceptionDetails.text));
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
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const evalValue = async (expression) => {
  const r = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true }, sessionId);
  if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails));
  return r.result?.value;
};
const setViewport = (w, h) =>
  send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: w < 500 }, sessionId);

await setViewport(width, height === 0 ? 1100 : height);
await send("Page.navigate", { url: panelURL }, sessionId);
await sleep(1200);
const locale = process.env.WEB_LOCALE;
const theme = process.env.SHOT_THEME;
const accent = process.env.SHOT_ACCENT;
if (mode === "login") {
  // 登录页：只设置语言/主题（不触发登录），重载后等待登录卡片出现。
  if (locale || theme || accent) {
    await evalValue(`(() => {
      ${locale ? `localStorage.setItem("mirage.locale", ${JSON.stringify(locale)});` : ""}
      ${theme ? `localStorage.setItem("mirage.theme", ${JSON.stringify(theme)});` : ""}
      ${accent ? `localStorage.setItem("mirage.accent", ${JSON.stringify(accent)});` : ""}
      return true;
    })()`);
    await send("Page.reload", {}, sessionId);
  }
  await sleep(1800);
  const ready = await evalValue("!!document.querySelector('.login-card')");
  if (!ready) {
    console.error("login card not found (panel 未启用鉴权？)");
    process.exitCode = 1;
  }
  const heap = await send("Runtime.getHeapUsage", {}, sessionId);
  const shot = await send("Page.captureScreenshot", { format: "png", fromSurface: true }, sessionId);
  const file = path.join(outDir, `${prefix}login.png`);
  fs.writeFileSync(file, Buffer.from(shot.data, "base64"));
  console.log(`${file}: ${(heap.usedSize / 1024).toFixed(0)} KiB JS heap`);
  await send("Target.closeTarget", { targetId });
  ws.close();
  process.exit(process.exitCode || 0);
}

if (locale || theme || accent) {
  await evalValue(`(() => {
    ${locale ? `localStorage.setItem("mirage.locale", ${JSON.stringify(locale)});` : ""}
    ${theme ? `localStorage.setItem("mirage.theme", ${JSON.stringify(theme)});` : ""}
    ${accent ? `localStorage.setItem("mirage.accent", ${JSON.stringify(accent)});` : ""}
    return true;
  })()`);
  await send("Page.reload", {}, sessionId);
}
await sleep(4200);

/** 通过 mock API 写入合成演示数据（可重复执行：已存在则跳过）。 */
async function seedDemo() {
  const api = async (method, path, body) => {
    const res = await fetch(`${panelURL}${path}`, {
      method,
      headers: body ? { "Content-Type": "application/json" } : undefined,
      body: body ? JSON.stringify(body) : undefined,
    });
    return res.ok ? res.json().catch(() => null) : null;
  };
  const nodeYaml = (names) =>
    "proxies:\n" +
    names
      .map(
        (name) =>
          `  - name: ${name}\n    type: ss\n    server: ${name.replace(/[^a-z0-9]+/gi, "-").replace(/^-|-$/g, "").toLowerCase()}.example.com\n    port: 443\n    cipher: aes-128-gcm\n    password: synthetic-only\n`
      )
      .join("");
  // 先看审计是否为空（创建档案本身也会写审计），避免重复写入演示写操作。
  const audit = await api("GET", "/api/v1/audit/actions?limit=5");
  const needWrites = !(audit?.actions ?? []).length;
  const existing = await api("GET", "/api/v1/profiles");
  const names = new Set((existing?.profiles ?? []).map((p) => p.name));
  if (!names.has("Demo 订阅")) {
    await api("POST", "/api/v1/profiles", {
      name: "Demo 订阅",
      type: "manual",
      interval_hours: 12,
      content: nodeYaml(["demo-node-a", "demo-node-b", "demo-node-c"]),
    });
  }
  if (!names.has("备用节点")) {
    await api("POST", "/api/v1/profiles", {
      name: "备用节点",
      type: "manual",
      interval_hours: 12,
      content: nodeYaml(["backup-node-a"]),
    });
  }
  if (needWrites) {
    await api("POST", "/api/v1/cache/dns/flush", {});
    await api("PATCH", "/api/v1/configs/runtime", { mode: "rule" });
    await api("PUT", "/api/v1/proxies/PROXY", { name: "node-a" });
  }
  const sync = await api("GET", "/api/v1/sync");
  if (sync?.can_run && !sync?.last_run) await api("POST", "/api/v1/sync/run", {});
  await sleep(1200);
}

if (process.env.SHOT_SEED === "1" && mode !== "login") await seedDemo();

let maxHeap = 0;
let overflowCount = 0;
const shoot = async (name, note = "") => {
  const heap = await send("Runtime.getHeapUsage", {}, sessionId);
  maxHeap = Math.max(maxHeap, heap.usedSize);
  const overflow = await evalValue("document.documentElement.scrollWidth - window.innerWidth");
  if (overflow > 1) {
    overflowCount += 1;
    console.warn(`  ! horizontal overflow ${overflow}px on ${name}`);
  }
  const shot = await send("Page.captureScreenshot", { format: "png", fromSurface: true }, sessionId);
  const file = path.join(outDir, name);
  fs.writeFileSync(file, Buffer.from(shot.data, "base64"));
  const rows = await evalValue("document.querySelectorAll('tbody tr').length");
  const heightPx = await evalValue("Math.round(document.documentElement.scrollHeight)");
  console.log(`${file}: ${(heap.usedSize / 1024).toFixed(0)} KiB JS heap, ${rows} rendered rows, page ${heightPx}px${note}`);
};

const want = (id) => only.length === 0 || only.includes(id);

if (want("overview")) {
  const overviewHeight = Number(process.env.SHOT_OVERVIEW_HEIGHT || 0);
  if (overviewHeight > 0 && overviewHeight !== height) await setViewport(width, overviewHeight);
  await sleep(overviewHeight > 0 && overviewHeight !== height ? 900 : 0);
  await shoot(`${prefix}overview.png`);
  if (overviewHeight > 0 && overviewHeight !== height) await setViewport(width, height);
}

const allTabs = ["connections", "traffic", "proxies", "subscriptions", "rules", "logs", "config", "settings"];
const tabs = only.length > 0 ? allTabs.filter((id) => only.includes(id)) : allTabs;
const availableTabs = await evalValue(
  "JSON.stringify([...document.querySelectorAll('[role=tab]')].map(b => b.id.replace('tab-','')))"
);
console.log("tabs:", availableTabs);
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
  await sleep(1600);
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

console.log(
  `summary: max JS heap ${(maxHeap / 1024).toFixed(0)} KiB, overflow pages ${overflowCount}, console errors/warnings ${consoleErrors.length}`
);
if (consoleErrors.length) {
  console.error("console:", consoleErrors.slice(0, 8).join(" | "));
  if (strict) process.exitCode = 1;
}
if (overflowCount > 0 && strict) process.exitCode = 1;
await send("Target.closeTarget", { targetId });
ws.close();
