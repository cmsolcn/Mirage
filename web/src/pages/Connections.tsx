import { createMemo, createSignal, Show } from "solid-js";
import { api } from "../api";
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

// 连接页：搜索 + 虚拟表格 + 关闭单条/全部（P2 交互）。
export default function ConnectionsPage(props: { connections: Connection[] }) {
  const [search, setSearch] = createSignal("");
  const [scrollTop, setScrollTop] = createSignal(0);
  const [hidden, setHidden] = createSignal<Set<string>>(new Set());
  const [hideAll, setHideAll] = createSignal(false);
  const [error, setError] = createSignal("");

  const visible = createMemo(() => {
    if (hideAll()) return [];
    const closed = hidden();
    return props.connections.filter((c) => !closed.has(c.id));
  });
  const filtered = createMemo(() => {
    const q = search().trim().toLowerCase();
    if (!q) return visible();
    return visible().filter((c) =>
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

  const closeOne = async (id: string) => {
    setError("");
    try {
      await api.closeConnection(id);
      const next = new Set(hidden());
      next.add(id);
      setHidden(next);
    } catch (e: unknown) {
      setError(String(e));
    }
  };

  const closeAll = async () => {
    if (!window.confirm("确定关闭全部连接？已建立的代理会话会中断。")) return;
    setError("");
    try {
      await api.closeAllConnections();
      setHideAll(true);
    } catch (e: unknown) {
      setError(String(e));
    }
  };

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <section class="panel">
        <div class="panel-head">
          <h2>连接</h2>
          <div class="toolbar-inline">
            <span class="muted">{filtered().length} 条</span>
            <button class="btn btn-xs btn-danger" onClick={closeAll}>
              关闭全部
            </button>
          </div>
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
          <span>操作</span>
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
                  <span>
                    <button class="btn btn-xs btn-ghost" onClick={() => closeOne(c.id)}>
                      关闭
                    </button>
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

// fmtTotalShort 连接表内的紧凑流量格式。
function fmtTotalShort(n: number): string {
  if (!n) return "0";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 ** 3) return `${(n / 1024 ** 2).toFixed(1)} MB`;
  return `${(n / 1024 ** 3).toFixed(2)} GB`;
}
