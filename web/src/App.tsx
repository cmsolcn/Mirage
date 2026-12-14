import { createSignal, For, onCleanup, onMount, Show } from "solid-js";

/** 内核元信息（/api/v1/meta）。 */
interface Meta {
  kind: string;
  version: string;
  started_at?: string;
}

/** 总览快照（/api/v1/overview）。 */
interface Overview {
  kind: string;
  version: string;
  mode?: string;
  up: number;
  down: number;
  up_total: number;
  down_total: number;
  connections: number;
  memory_inuse: number;
  memory_limit: number;
}

interface Traffic {
  up: number;
  down: number;
  up_total: number;
  down_total: number;
}

interface Connection {
  id: string;
  start: string;
  host?: string;
  network?: string;
  type?: string;
  rule?: string;
  rule_payload?: string;
  chains?: string[];
  source_ip?: string;
  source_port?: string;
  destination_ip?: string;
  destination_port?: string;
  upload: number;
  download: number;
}

interface LogEntry {
  time: string;
  level: string;
  message: string;
}

const RULE_ZH: Record<string, string> = {
  Match: "匹配（兜底）",
  GeoIP: "GeoIP 地域",
  GEOSITE: "域名集合",
  IPCIDR: "IP 段",
  SRCIPCIDR: "来源 IP 段",
  DSTPORT: "目标端口",
  Domain: "域名",
  DomainSuffix: "域名后缀",
  DomainKeyword: "域名关键字",
  RuleSet: "规则集",
  ProcessName: "进程名",
  Network: "网络类型",
  InboundPort: "入站端口",
};

const TIME_FMT = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hour12: false,
});

function ruleText(rule?: string, payload?: string): string {
  if (!rule) return "-";
  const zh = RULE_ZH[rule] ?? rule;
  return payload ? `${zh} · ${payload}` : zh;
}

function fmtTotal(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0 MB";
  const gb = n / 1024 ** 3;
  if (gb >= 1024) return `${(gb / 1024).toFixed(2)} TB`;
  if (gb >= 1) return `${gb.toFixed(2)} GB`;
  return `${(n / 1024 ** 2).toFixed(2)} MB`;
}

function fmtRate(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0 B/s";
  if (n >= 1024 ** 2) return `${(n / 1024 ** 2).toFixed(2)} MB/s`;
  if (n >= 1024) return `${(n / 1024).toFixed(1)} KB/s`;
  return `${n.toFixed(0)} B/s`;
}

function fmtTime(ts: string): string {
  if (!ts) return "-";
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return ts;
  return TIME_FMT.format(d).replace(/\//g, "-");
}

/** 主面板：P1 只读视图（总览 + 连接 + 日志），数据全部来自 SSE。 */
export default function App() {
  const [meta, setMeta] = createSignal<Meta | null>(null);
  const [overview, setOverview] = createSignal<Overview | null>(null);
  const [traffic, setTraffic] = createSignal<Traffic | null>(null);
  const [connections, setConnections] = createSignal<Connection[]>([]);
  const [logs, setLogs] = createSignal<LogEntry[]>([]);
  const [live, setLive] = createSignal(false);
  const [error, setError] = createSignal("");

  async function loadOverview() {
    try {
      const [metaRes, overviewRes] = await Promise.all([
        fetch("/api/v1/meta"),
        fetch("/api/v1/overview"),
      ]);
      if (!metaRes.ok || !overviewRes.ok) throw new Error(`HTTP ${metaRes.status}/${overviewRes.status}`);
      setMeta(await metaRes.json());
      setOverview(await overviewRes.json());
      setError("");
    } catch (err) {
      setError(`读取内核数据失败：${String(err)}`);
    }
  }

  onMount(() => {
    void loadOverview();
    const es = new EventSource("/api/v1/events");
    es.addEventListener("open", () => setLive(true));
    es.addEventListener("error", () => setLive(false));
    es.addEventListener("traffic", (ev) => {
      setTraffic(JSON.parse((ev as MessageEvent).data) as Traffic);
    });
    es.addEventListener("connections", (ev) => {
      const data = JSON.parse((ev as MessageEvent).data) as { connections?: Connection[] };
      setConnections(data.connections ?? []);
    });
    es.addEventListener("log", (ev) => {
      const entry = JSON.parse((ev as MessageEvent).data) as LogEntry;
      setLogs((prev) => [entry, ...prev].slice(0, 50));
    });
    const timer = window.setInterval(() => void loadOverview(), 5000);
    onCleanup(() => {
      window.clearInterval(timer);
      es.close();
    });
  });

  const upRate = () => traffic()?.up ?? overview()?.up ?? 0;
  const downRate = () => traffic()?.down ?? overview()?.down ?? 0;
  const upTotal = () => traffic()?.up_total ?? overview()?.up_total ?? 0;
  const downTotal = () => traffic()?.down_total ?? overview()?.down_total ?? 0;
  const connCount = () => connections().length || overview()?.connections || 0;

  return (
    <div class="shell">
      <header class="topbar">
        <div class="brand">
          <span class="logo">◈</span>
          <div>
            <h1>Mirage Panel</h1>
            <p class="sub">
              <Show when={meta()} fallback="连接中…">
                {(m) => (
                  <>
                    {m().kind} · {m().version} · {overview()?.mode ?? "-"}
                  </>
                )}
              </Show>
            </p>
          </div>
        </div>
        <div class="status">
          <span class={`dot ${live() ? "ok" : "warn"}`} />
          {live() ? "实时连接" : "已断开/重连中"}
          <button class="btn" onClick={() => void loadOverview()}>
            刷新
          </button>
        </div>
      </header>

      <Show when={error()}>
        <div class="banner">{error()}</div>
      </Show>

      <section class="cards">
        <Card label="上传速率" value={fmtRate(upRate())} />
        <Card label="下载速率" value={fmtRate(downRate())} />
        <Card label="上传总量" value={fmtTotal(upTotal())} />
        <Card label="下载总量" value={fmtTotal(downTotal())} />
        <Card label="活动连接" value={String(connCount())} />
        <Card
          label="内存"
          value={fmtTotal(overview()?.memory_inuse ?? 0)}
          hint={overview()?.memory_limit ? `上限 ${fmtTotal(overview()!.memory_limit)}` : undefined}
        />
      </section>

      <section class="panel">
        <div class="panel-head">
          <h2>连接</h2>
          <span class="muted">{connections().length} 条</span>
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>时间</th>
                <th>主机</th>
                <th>规则</th>
                <th>链路</th>
                <th>来源 → 目标</th>
                <th class="num">↓</th>
                <th class="num">↑</th>
              </tr>
            </thead>
            <tbody>
              <For each={connections()} fallback={<tr><td colSpan={7} class="empty">暂无活动连接</td></tr>}>
                {(c) => (
                  <tr>
                    <td class="nowrap">{fmtTime(c.start)}</td>
                    <td class="host">{c.host || `${c.destination_ip ?? ""}:${c.destination_port ?? ""}`}</td>
                    <td>{ruleText(c.rule, c.rule_payload)}</td>
                    <td class="nowrap">{c.chains?.join(" → ") || "-"}</td>
                    <td class="nowrap">
                      {c.source_ip ?? "-"} → {c.destination_ip ?? "-"}
                    </td>
                    <td class="num">{fmtTotal(c.download)}</td>
                    <td class="num">{fmtTotal(c.upload)}</td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </div>
      </section>

      <section class="panel">
        <div class="panel-head">
          <h2>内核日志</h2>
          <span class="muted">最近 {logs().length} 条</span>
        </div>
        <ul class="logs">
          <For each={logs()} fallback={<li class="empty">暂无日志</li>}>
            {(entry) => (
              <li>
                <span class="ts">{fmtTime(entry.time)}</span>
                <span class={`lvl ${entry.level}`}>{entry.level}</span>
                <span>{entry.message}</span>
              </li>
            )}
          </For>
        </ul>
      </section>
    </div>
  );
}

function Card(props: { label: string; value: string; hint?: string }) {
  return (
    <div class="card">
      <div class="card-label">{props.label}</div>
      <div class="card-value">{props.value}</div>
      <Show when={props.hint}>
        <div class="card-hint">{props.hint}</div>
      </Show>
    </div>
  );
}
