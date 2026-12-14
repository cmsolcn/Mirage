import { createSignal, For, onCleanup, onMount, Show } from "solid-js";
import {
  api,
  subscribeEvents,
  type Connection,
  type LogEntry,
  type Meta,
  type Overview,
  type Traffic,
  type TrafficPoint,
} from "./api";
import OverviewPage from "./pages/Overview";
import ConnectionsPage from "./pages/Connections";
import TrafficPage from "./pages/Traffic";
import ProxiesPage from "./pages/Proxies";
import RulesPage from "./pages/Rules";
import LogsPage from "./pages/Logs";
import ConfigPage from "./pages/Config";

type Tab = "overview" | "connections" | "traffic" | "proxies" | "rules" | "logs" | "config";

const TABS: { id: Tab; label: string }[] = [
  { id: "overview", label: "总览" },
  { id: "connections", label: "连接" },
  { id: "traffic", label: "流量" },
  { id: "proxies", label: "代理" },
  { id: "rules", label: "规则" },
  { id: "logs", label: "日志" },
  { id: "config", label: "配置" },
];

const MAX_POINTS = 120;
const MAX_LOGS = 500;

export default function App() {
  const [tab, setTab] = createSignal<Tab>("overview");
  const [meta, setMeta] = createSignal<Meta | null>(null);
  const [overview, setOverview] = createSignal<Overview | null>(null);
  const [points, setPoints] = createSignal<TrafficPoint[]>([]);
  const [connections, setConnections] = createSignal<Connection[]>([]);
  const [logs, setLogs] = createSignal<LogEntry[]>([]);
  const [error, setError] = createSignal("");

  const refreshOverview = () => {
    api
      .overview()
      .then((ov) => {
        setOverview(ov);
        setError("");
      })
      .catch((e: unknown) => setError(String(e)));
  };

  onMount(() => {
    api
      .meta()
      .then(setMeta)
      .catch((e: unknown) => setError(String(e)));
    refreshOverview();
    api
      .connections()
      .then(setConnections)
      .catch(() => undefined);
    api
      .logs("", 200)
      .then(setLogs)
      .catch(() => undefined);

    const stop = subscribeEvents({
      traffic: (data) => {
        const t = data as Traffic;
        setPoints((prev) => {
          const next = [...prev, { t: Math.floor(Date.now() / 1000), up: t.up, down: t.down }];
          return next.length > MAX_POINTS ? next.slice(next.length - MAX_POINTS) : next;
        });
      },
      connections: (data) => {
        setConnections((data as { connections?: Connection[] }).connections ?? []);
      },
      log: (data) => {
        const entry = data as LogEntry;
        setLogs((prev) => {
          const next = [...prev, entry];
          return next.length > MAX_LOGS ? next.slice(next.length - MAX_LOGS) : next;
        });
      },
    });
    const timer = window.setInterval(refreshOverview, 5000);
    onCleanup(() => {
      stop();
      window.clearInterval(timer);
    });
  });

  return (
    <div class="app">
      <header class="app-header">
        <div class="brand">
          <span class="brand-mark">M</span>
          <div>
            <h1>Mirage</h1>
            <div class="muted small">
              {meta() ? `${meta()?.kind} ${meta()?.version}` : "连接中…"} · 自研面板
            </div>
          </div>
        </div>
        <nav class="tabs">
          <For each={TABS}>
            {(t) => (
              <button
                classList={{ tab: true, active: tab() === t.id }}
                onClick={() => setTab(t.id)}
                type="button"
              >
                {t.label}
              </button>
            )}
          </For>
        </nav>
      </header>

      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>

      <main class="app-main">
        <Show when={tab() === "overview"}>
          <OverviewPage meta={meta()} overview={overview()} points={points()} />
        </Show>
        <Show when={tab() === "connections"}>
          <ConnectionsPage connections={connections()} />
        </Show>
        <Show when={tab() === "traffic"}>
          <TrafficPage points={points()} />
        </Show>
        <Show when={tab() === "proxies"}>
          <ProxiesPage />
        </Show>
        <Show when={tab() === "rules"}>
          <RulesPage />
        </Show>
        <Show when={tab() === "logs"}>
          <LogsPage logs={logs()} />
        </Show>
        <Show when={tab() === "config"}>
          <ConfigPage />
        </Show>
      </main>

      <footer class="app-footer muted small">
        Mirage 面板 P1 · SSE 单条上游流 · 预算：JS gzip ≤ 120KB / 浏览堆 ≤ 25MB@500 连接
      </footer>
    </div>
  );
}
