import { createMemo, createSignal } from "solid-js";
import { fmtAge, fmtTime, ruleZh } from "../format";
import { virtualRange } from "../virtual";
import type { Connection } from "../api";

const ROW_HEIGHT = 40;
const VIEWPORT = 520;

function dest(c: Connection): string {
  const ip = c.destination_ip ?? "";
  const port = c.destination_port ?? "";
  return port ? `${ip}:${port}` : ip || "-";
}

function source(c: Connection): string {
  const ip = c.source_ip ?? "";
  const port = c.source_port ?? "";
  return port ? `${ip}:${port}` : ip || "-";
}

// 连接页：搜索 + 虚拟表格（只渲染可视窗口，500+ 行仍保持流畅）。
export default function ConnectionsPage(props: { connections: Connection[] }) {
  const [search, setSearch] = createSignal("");
  const [scrollTop, setScrollTop] = createSignal(0);

  const filtered = createMemo(() => {
    const q = search().trim().toLowerCase();
    if (!q) return props.connections;
    return props.connections.filter((c) =>
      [
        c.host,
        c.rule,
        c.rule_payload,
        c.source_ip,
        c.destination_ip,
        c.process,
        (c.chains ?? []).join(" "),
      ]
        .join(" ")
        .toLowerCase()
        .includes(q),
    );
  });
  const range = createMemo(() => virtualRange(filtered().length, scrollTop(), VIEWPORT, ROW_HEIGHT));
  const rows = createMemo(() => filtered().slice(range().start, range().end));

  return (
    <div class="page">
      <section class="panel">
        <div class="panel-head">
          <h2>连接</h2>
          <span class="muted">{filtered().length} 条</span>
        </div>
        <div class="toolbar">
          <input
            class="input"
            placeholder="搜索 主机 / 规则 / IP / 进程 / 链路"
            value={search()}
            onInput={(e) => {
              setSearch(e.currentTarget.value);
              setScrollTop(0);
            }}
          />
        </div>
        <div class="vt-head">
          <span>时间</span>
          <span>主机</span>
          <span>规则</span>
          <span>链路</span>
          <span>来源 → 目标</span>
          <span class="num">↑ / ↓</span>
        </div>
        <div
          class="vt-scroll"
          style={`height: ${VIEWPORT}px`}
          onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
        >
          <div style={`height: ${range().totalHeight}px; position: relative`}>
            <div style={`transform: translateY(${range().offsetY}px)`}>
              {rows().map((c) => (
                <div class="vt-row" style={`height: ${ROW_HEIGHT}px`} title={`${c.id} ${c.type ?? ""}`}>
                  <span class="muted">{fmtTime(c.start)}</span>
                  <span class="ellipsis">{c.host || c.sniff_host || "-"}</span>
                  <span class="ellipsis">
                    {ruleZh(c.rule ?? "", c.rule_payload)}
                    <span class="muted"> · {fmtAge(c.start)}</span>
                  </span>
                  <span class="ellipsis">{(c.chains ?? []).join(" → ") || "-"}</span>
                  <span class="ellipsis muted">
                    {source(c)} → {dest(c)}
                  </span>
                  <span class="num">
                    {fmtTotalShort(c.upload)} / {fmtTotalShort(c.download)}
                  </span>
                </div>
              ))}
            </div>
          </div>
        </div>
      </section>
    </div>
  );
}

function fmtTotalShort(bytes: number): string {
  if (!bytes) return "0";
  const kb = bytes / 1024;
  if (kb < 1024) return `${kb.toFixed(0)}K`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(1)}M`;
  return `${(mb / 1024).toFixed(2)}G`;
}
