#!/usr/bin/env node
// 前端体积门禁（design §16.4）：首屏 JS gzip ≤120KB，CSS gzip ≤15KB。
import { readdirSync, readFileSync, statSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { join } from "node:path";

const DIST = new URL("../dist/", import.meta.url).pathname;
const LIMITS = { js: 120 * 1024, css: 15 * 1024 };

function walk(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walk(p));
    else out.push(p);
  }
  return out;
}

let files;
try {
  files = walk(DIST);
} catch {
  console.error(`budget: 未找到构建产物 ${DIST}，请先运行 npm run build`);
  process.exit(1);
}

const sums = { js: 0, css: 0 };
for (const file of files) {
  const ext = file.split(".").pop();
  if (ext !== "js" && ext !== "css") continue;
  const gz = gzipSync(readFileSync(file), { level: 9 }).length;
  sums[ext] += gz;
  console.log(`${ext.padEnd(3)} ${(gz / 1024).toFixed(1).padStart(7)} KB gzip  ${file.replace(DIST, "")}`);
}

const failed = [];
for (const kind of ["js", "css"]) {
  const limit = kind === "js" ? LIMITS.js : LIMITS.css;
  const ok = sums[kind] <= limit;
  console.log(
    `${kind.toUpperCase()} 合计 ${(sums[kind] / 1024).toFixed(1)} KB / 上限 ${(limit / 1024).toFixed(0)} KB  ${ok ? "OK" : "FAIL"}`,
  );
  if (!ok) failed.push(kind);
}

if (statSync(DIST).isDirectory() && failed.length > 0) {
  console.error(`budget: 超预算 ${failed.join(", ")}`);
  process.exit(1);
}
console.log("budget: OK");
