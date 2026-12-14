import { createEffect, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import {
  api,
  authAPI,
  isUnauthorized,
  subscribeEvents,
  type Connection,
  type LogEntry,
  type MemoryPoint,
  type Meta,
  type Overview,
  type Proxy,
  type Rule,
  type TagStat,
  type Traffic,
  type TrafficPoint,
} from "./api";
import { initLocale, locale, setLocale, t } from "./i18n";
import { initTheme, setThemeMode, themeMode, type ThemeMode } from "./theme";
import { readHashTab } from "./persist";
import { setUnsaved, unsaved } from "./guard";
import { Dialog, Icon, ToastHost, type IconName } from "./components/ui";
import OverviewPage from "./pages/Overview";
import ConnectionsPage from "./pages/Connections";
import TrafficPage from "./pages/Traffic";
import ProxiesPage from "./pages/Proxies";
import RulesPage from "./pages/Rules";
import LogsPage from "./pages/Logs";
import ConfigPage from "./pages/Config";
import SettingsPage from "./pages/Settings";
import SubscriptionsPage from "./pages/Subscriptions";
import Login from "./pages/Login";

type Tab = "overview" | "connections" | "traffic" | "proxies" | "subscriptions" | "rules" | "logs" | "config" | "settings";

const THEME_OPTIONS: { mode: ThemeMode; icon: IconName }[] = [
  { mode: "auto", icon: "monitor" },
  { mode: "light", icon: "sun" },
  { mode: "dark", icon: "moon" },
];

const TABS: { id: Tab; key: string; icon: IconName }[] = [
  { id: "overview", key: "tab.overview", icon: "overview" },
  { id: "connections", key: "tab.connections", icon: "connections" },
  { id: "traffic", key: "tab.traffic", icon: "traffic" },
  { id: "proxies", key: "tab.proxies", icon: "proxies" },
  { id: "subscriptions", key: "tab.subscriptions", icon: "cloud" },
  { id: "rules", key: "tab.rules", icon: "rules" },
  { id: "logs", key: "tab.logs", icon: "logs" },
  { id: "config", key: "tab.config", icon: "config" },
  { id: "settings", key: "tab.settings", icon: "settings" },
];

const TAB_IDS = TABS.map((item) => item.id);

const MAX_POINTS = 300;
const MAX_MEMORY = 300;
const MAX_PEAKS = 300;
const MAX_LOGS = 500;

interface ConnPeak {
  t: number;
  n: number;
}

function Panel(props: { user: string; onLogout: () => void }) {
  const [tab, setTab] = createSignal<Tab>(
    readHashTab(typeof window === "undefined" ? "" : window.location.hash, TAB_IDS, "overview"),
  );
  const [pendingTab, setPendingTab] = createSignal<Tab | null>(null);
  const [meta, setMeta] = createSignal<Meta | null>(null);
  const [overview, setOverview] = createSignal<Overview | null>(null);
  const [points, setPoints] = createSignal<TrafficPoint[]>([]);
  const [memoryPoints, setMemoryPoints] = createSignal<MemoryPoint[]>([]);
  const [connPeaks, setConnPeaks] = createSignal<ConnPeak[]>([]);
  const [connections, setConnections] = createSignal<Connection[]>([]);
  const [proxies, setProxies] = createSignal<Proxy[]>([]);
  const [rules, setRules] = createSignal<Rule[]>([]);
  const [logs, setLogs] = createSignal<LogEntry[]>([]);
  const [tags, setTags] = createSignal<TagStat[]>([]);
  const [error, setError] = createSignal("");

  // Xray 无连接列表 / 代理分组 / 规则 / 配置写 API：能力降级时只保留统计页面（D16/§16.6）。
  const isXray = () => meta()?.kind === "xray";
  const visibleTabs = () =>
    isXray()
      ? TABS.filter(
          (item) =>
            item.id === "overview" ||
            item.id === "traffic" ||
            item.id === "subscriptions" ||
            item.id === "config" ||
            item.id === "settings",
        )
      : TABS;

  const syncHash = (next: Tab) => {
    if (typeof window === "undefined") return;
    const target = `#/${next}`;
    if (window.location.hash !== target) window.history.replaceState(null, "", target);
  };

  /** O3 交互：切换 tab；配置页有未保存修改时先弹确认（guard.unsaved）。 */
  const requestTab = (next: Tab) => {
    if (next === tab()) return;
    if (unsaved()) {
      setPendingTab(next);
      return;
    }
    setTab(next);
    syncHash(next);
  };

  const leaveTab = () => {
    const next = pendingTab();
    setPendingTab(null);
    if (!next) return;
    setUnsaved(false);
    setTab(next);
    syncHash(next);
  };

  createEffect(() => {
    if (isXray() && !["overview", "traffic", "subscriptions", "config", "settings"].includes(tab())) {
      setTab("overview");
      syncHash("overview");
    }
  });

  const refreshOverview = () => {
    api
      .overview()
      .then((ov) => {
        setOverview(ov);
        setError("");
        if (!isXray()) {
          api.proxies().then(setProxies).catch(() => undefined);
          api.rules().then(setRules).catch(() => undefined);
        }
      })
      .catch((e: unknown) => setError(String(e)));
  };

  // Xray 模式：拉取按 tag 聚合的流量（与 overview 同周期，成本低）。
  const refreshTags = () => {
    if (!isXray()) return;
    api.xrayTags().then(setTags).catch(() => undefined);
  };

  const onTabKeydown = (event: KeyboardEvent, index: number) => {
    const tabs = visibleTabs();
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
    event.preventDefault();
    const delta = event.key === "ArrowRight" ? 1 : -1;
    const next = tabs[(index + delta + tabs.length) % tabs.length];
    requestTab(next.id);
    const el = document.querySelector<HTMLButtonElement>(`#tab-${next.id}`);
    el?.focus();
  };

  onMount(() => {
    // O3：hash 路由（#/<tab>），浏览器前进/后退可直达；未保存时拦截并还原。
    const onHash = () => {
      const hash = window.location.hash;
      if (!hash.startsWith("#/")) return;
      const next = readHashTab(hash, TAB_IDS, "overview");
      if (next === tab()) return;
      if (unsaved()) {
        syncHash(tab());
        setPendingTab(next);
        return;
      }
      setTab(next);
    };
    window.addEventListener("hashchange", onHash);
    onCleanup(() => window.removeEventListener("hashchange", onHash));
    syncHash(tab());

    // O3：/ 快捷键聚焦当前页搜索框（输入框内不触发）。
    const onShortcut = (event: KeyboardEvent) => {
      if (event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      const tag = target?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target?.isContentEditable) return;
      const search = document.querySelector<HTMLInputElement>("#page-search");
      if (!search || search.offsetParent === null) return;
      event.preventDefault();
      search.focus();
      search.select();
    };
    window.addEventListener("keydown", onShortcut);
    onCleanup(() => window.removeEventListener("keydown", onShortcut));

    api
      .meta()
      .then((m) => {
        setMeta(m);
        // Xray 模式：meta 就绪后立即拉一次标签流量，避免首屏等待 5s 轮询。
        if (m.kind === "xray") refreshTags();
      })
      .catch((e: unknown) => setError(String(e)));
    refreshOverview();
    refreshTags();
    api
      .connections()
      .then(setConnections)
      .catch(() => undefined);
    api
      .logs("", 200)
      .then(setLogs)
      .catch(() => undefined);

    // 静态预览（截图/文档）：?offline=1 时跳过 SSE 与轮询，避免长连接让无头浏览器无法判定页面加载完成。
    const offline = typeof window !== "undefined" && new URLSearchParams(window.location.search).has("offline");
    if (offline) {
      return;
    }

    const stop = subscribeEvents({
      traffic: (data) => {
        const item = data as Traffic;
        setPoints((prev) => {
          const next = [...prev, { t: Math.floor(Date.now() / 1000), up: item.up, down: item.down }];
          return next.length > MAX_POINTS ? next.slice(next.length - MAX_POINTS) : next;
        });
      },
      memory: (data) => {
        const item = data as { inuse?: number; oslimit?: number };
        const limit = item.oslimit ?? 0;
        setMemoryPoints((prev) => {
          const next = [...prev, { t: Math.floor(Date.now() / 1000), inuse: item.inuse ?? 0, limit }];
          return next.length > MAX_MEMORY ? next.slice(next.length - MAX_MEMORY) : next;
        });
      },
      connections: (data) => {
        const list = (data as { connections?: Connection[] }).connections ?? [];
        setConnections(list);
        setConnPeaks((prev) => {
          const next = [...prev, { t: Math.floor(Date.now() / 1000), n: list.length }];
          return next.length > MAX_PEAKS ? next.slice(next.length - MAX_PEAKS) : next;
        });
      },
      log: (data) => {
        const entry = data as LogEntry;
        setLogs((prev) => {
          const next = [...prev, entry];
          return next.length > MAX_LOGS ? next.slice(next.length - MAX_LOGS) : next;
        });
      },
    });
    const timer = window.setInterval(() => {
      refreshOverview();
      refreshTags();
    }, 5000);
    onCleanup(() => {
      stop();
      window.clearInterval(timer);
    });
  });

  return (
    <div class="app">
      <a class="skip-link" href="#main">
        {t("skip.content")}
      </a>
      <header class="app-header">
        <div class="brand">
          <span class="brand-mark" aria-hidden="true">
            M
          </span>
          <div>
            <h1>Mirage</h1>
            <div class="muted small">
              {meta()
                ? `${meta()?.kind} ${meta()?.version}${overview()?.mode ? ` · ${overview()?.mode}` : ""}`
                : t("app.connecting")}
            </div>
          </div>
        </div>
        <nav class="tabs" role="tablist" aria-label="Mirage panel sections">
          <For each={visibleTabs()}>
            {(item, index) => (
              <button
                id={`tab-${item.id}`}
                classList={{ tab: true, active: tab() === item.id }}
                onClick={() => requestTab(item.id)}
                onKeyDown={(event) => onTabKeydown(event, index())}
                role="tab"
                aria-selected={tab() === item.id}
                tabindex={tab() === item.id ? 0 : -1}
                type="button"
              >
                <Icon name={item.icon} />
                {t(item.key)}
              </button>
            )}
          </For>
        </nav>
        <div class="header-actions">
          <Show when={props.user}>
            <span class="user-chip" title={props.user}>
              <Icon name="users" />
              {props.user}
            </span>
            <button class="btn btn-ghost btn-sm" onClick={props.onLogout}>
              <Icon name="logout" />
              {t("action.logout")}
            </button>
          </Show>
          <div class="segmented" role="group" aria-label={t("action.theme")}>
            <For each={THEME_OPTIONS}>
              {(option) => (
                <button
                  type="button"
                  class="seg-btn"
                  aria-pressed={themeMode() === option.mode}
                  aria-label={t(`theme.${option.mode}`)}
                  title={t(`theme.${option.mode}`)}
                  onClick={() => setThemeMode(option.mode)}
                >
                  <Icon name={option.icon} />
                </button>
              )}
            </For>
          </div>
          <div class="segmented segmented-lang" role="group" aria-label={t("action.lang")}>
            <span class="seg-label" aria-hidden="true">
              <Icon name="globe" />
            </span>
            <button
              type="button"
              class="seg-btn seg-btn-text"
              aria-pressed={locale() === "zh"}
              title="中文"
              onClick={() => setLocale("zh")}
            >
              中
            </button>
            <button
              type="button"
              class="seg-btn seg-btn-text"
              aria-pressed={locale() === "en"}
              title="English"
              onClick={() => setLocale("en")}
            >
              EN
            </button>
          </div>
        </div>
      </header>

      <ToastHost />
      <Show when={error()}>
        <div class="error-banner" role="alert">
          {error()}
        </div>
      </Show>

      <Show when={isXray()}>
        <div class="notice">{t("notice.xray")}</div>
      </Show>
      <main class="app-main" id="main" tabindex="-1">
        <Show when={tab() === "overview"}>
          <OverviewPage
            meta={meta()}
            overview={overview()}
            points={points()}
            memory={memoryPoints()}
            connPeaks={connPeaks()}
            connections={connections()}
            proxies={proxies()}
            rules={rules()}
            tags={tags()}
            onRefresh={refreshOverview}
          />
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
        <Show when={tab() === "subscriptions"}>
          <SubscriptionsPage />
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
        <Show when={tab() === "settings"}>
          <SettingsPage />
        </Show>
      </main>

      <footer class="app-footer muted small">{t("footer.budget")}</footer>

      <Dialog
        open={pendingTab() !== null}
        title={t("unsaved.title")}
        icon="alert"
        confirmLabel={t("unsaved.leave")}
        cancelLabel={t("unsaved.stay")}
        danger
        onCancel={() => setPendingTab(null)}
        onConfirm={leaveTab}
      >
        <p class="muted">{t("unsaved.body")}</p>
      </Dialog>
    </div>
  );
}

/** App 负责 P6 鉴权门禁：先恢复会话，未登录时展示登录页，其余渲染面板。 */
export default function App() {
  const [checked, setChecked] = createSignal(false);
  const [required, setRequired] = createSignal(false);
  const [user, setUser] = createSignal("");
  const [error, setError] = createSignal("");

  onMount(() => {
    initLocale();
    initTheme();
    authAPI
      .session()
      .then((session) => setUser(session.user))
      .catch((e: unknown) => {
        if (isUnauthorized(e)) setRequired(true);
        else setError(String(e));
      })
      .finally(() => setChecked(true));
  });

  const logout = () => {
    authAPI
      .logout()
      .catch(() => undefined)
      .finally(() => {
        setUser("");
        setRequired(true);
      });
  };

  return (
    <Show when={checked()} fallback={<div class="boot muted">{t("app.loading")}</div>}>
      <Show when={required() && !user()} fallback={<Panel user={user()} onLogout={logout} />}>
        <Login onLoggedIn={(name) => setUser(name)} />
      </Show>
      <Show when={error()}>
        <div class="error-banner" role="alert">
          {error()}
        </div>
      </Show>
    </Show>
  );
}
