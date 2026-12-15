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
import { EMPTY_CONN_SUMMARY, EMPTY_EGRESS, summarizeConnections, summarizeEgress, topRulesByHits, type ConnSummary, type EgressSummary } from "./summary";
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
type NavGroup = "overview" | "network" | "system";

const THEME_OPTIONS: { mode: ThemeMode; icon: IconName }[] = [
  { mode: "auto", icon: "monitor" },
  { mode: "light", icon: "sun" },
  { mode: "dark", icon: "moon" },
];

const TABS: { id: Tab; key: string; icon: IconName; group: NavGroup }[] = [
  { id: "overview", key: "tab.overview", icon: "overview", group: "overview" },
  { id: "traffic", key: "tab.traffic", icon: "traffic", group: "overview" },
  { id: "connections", key: "tab.connections", icon: "connections", group: "network" },
  { id: "proxies", key: "tab.proxies", icon: "proxies", group: "network" },
  { id: "subscriptions", key: "tab.subscriptions", icon: "cloud", group: "network" },
  { id: "rules", key: "tab.rules", icon: "rules", group: "system" },
  { id: "logs", key: "tab.logs", icon: "logs", group: "system" },
  { id: "config", key: "tab.config", icon: "config", group: "system" },
  { id: "settings", key: "tab.settings", icon: "settings", group: "system" },
];
const NAV_GROUPS: { id: NavGroup; key: string }[] = [
  { id: "overview", key: "nav.group.overview" },
  { id: "network", key: "nav.group.network" },
  { id: "system", key: "nav.group.system" },
];
const TAB_IDS = TABS.map((item) => item.id);
const GROUP_LABEL_KEY = (group: NavGroup) => (group === "overview" ? "nav.group.overview" : group === "network" ? "nav.group.network" : "nav.group.system");

const MAX_POINTS = 300;
const MAX_MEMORY = 300;
const MAX_PEAKS = 300;
const MAX_LOGS = 200;

interface ConnPeak {
  t: number;
  n: number;
}

interface Command {
  id: string;
  label: string;
  hint: string;
  icon: IconName;
  run: () => void;
}

function Panel(props: { user: string; onLogout: () => void }) {
  const [tab, setTab] = createSignal<Tab>(
    readHashTab(typeof window === "undefined" ? "" : window.location.hash, TAB_IDS, "overview"),
  );
  const [pendingTab, setPendingTab] = createSignal<Tab | null>(null);
  const [sidebarOpen, setSidebarOpen] = createSignal(false);
  const [paletteOpen, setPaletteOpen] = createSignal(false);
  const [paletteQuery, setPaletteQuery] = createSignal("");
  const [paletteIndex, setPaletteIndex] = createSignal(0);
  let paletteInput: HTMLInputElement | undefined;

  const [meta, setMeta] = createSignal<Meta | null>(null);
  const [overview, setOverview] = createSignal<Overview | null>(null);
  const [points, setPoints] = createSignal<TrafficPoint[]>([]);
  const [memoryPoints, setMemoryPoints] = createSignal<MemoryPoint[]>([]);
  const [connPeaks, setConnPeaks] = createSignal<ConnPeak[]>([]);
  const [connSummary, setConnSummary] = createSignal<ConnSummary>(EMPTY_CONN_SUMMARY);
  const [egress, setEgress] = createSignal<EgressSummary>(EMPTY_EGRESS);
  const [topRuleList, setTopRuleList] = createSignal<Rule[]>([]);
  const [connections, setConnections] = createSignal<Connection[]>([]);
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

  /** 进入/离开 tab 时按需加载并释放重内存数据（连接列表只属于 Connections，日志只属于 Logs）。 */
  const prepareTab = (next: Tab) => {
    if (next === "connections" && !isXray() && connections().length === 0) {
      api.connections().then(setConnections).catch(() => undefined);
    }
    if (next === "logs" && logs().length === 0) {
      api.logs("", 100).then(setLogs).catch(() => undefined);
    }
    if (next !== "connections" && connections().length > 0) setConnections([]);
    if (next !== "logs" && logs().length > 0) setLogs([]);
    if (next === "overview" && !isXray()) loadOverviewExtras();
  };

  /** O3 交互：切换 tab；配置页有未保存修改时先弹确认（guard.unsaved）。 */
  const requestTab = (next: Tab) => {
    setSidebarOpen(false);
    if (next === tab()) return;
    if (unsaved()) {
      setPendingTab(next);
      return;
    }
    setTab(next);
    syncHash(next);
    prepareTab(next);
  };

  const leaveTab = () => {
    const next = pendingTab();
    setPendingTab(null);
    if (!next) return;
    setUnsaved(false);
    setTab(next);
    syncHash(next);
    prepareTab(next);
  };

  createEffect(() => {
    if (isXray() && !["overview", "traffic", "subscriptions", "config", "settings"].includes(tab())) {
      setTab("overview");
      syncHash("overview");
      prepareTab("overview");
    }
  });

  const loadOverviewExtras = () => {
    if (isXray()) return;
    api.proxies().then((list) => setEgress(summarizeEgress(list))).catch(() => undefined);
    api.rules().then((list) => setTopRuleList(topRulesByHits(list))).catch(() => undefined);
  };

  const refreshOverview = () => {
    api
      .overview()
      .then((ov) => {
        setOverview(ov);
        setError("");
        if (!isXray() && tab() === "overview") loadOverviewExtras();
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

  const commands = (): Command[] => {
    const pages: Command[] = visibleTabs().map((item) => ({
      id: `tab:${item.id}`,
      label: t(item.key),
      hint: t(GROUP_LABEL_KEY(item.group)),
      icon: item.icon,
      run: () => requestTab(item.id),
    }));
    const themes: Command[] = THEME_OPTIONS.map((option) => ({
      id: `theme:${option.mode}`,
      label: t(`theme.${option.mode}`),
      hint: t("action.theme"),
      icon: option.icon,
      run: () => setThemeMode(option.mode),
    }));
    const langs: Command[] = [
      { id: "lang:zh", label: "中文", hint: t("action.lang"), icon: "globe" as IconName, run: () => setLocale("zh") },
      { id: "lang:en", label: "English", hint: t("action.lang"), icon: "globe" as IconName, run: () => setLocale("en") },
    ];
    return [...pages, ...themes, ...langs];
  };

  const paletteResults = () => {
    const query = paletteQuery().trim().toLowerCase();
    const list = commands();
    return query ? list.filter((item) => `${item.label} ${item.hint}`.toLowerCase().includes(query)) : list;
  };

  const openPalette = () => {
    setPaletteQuery("");
    setPaletteIndex(0);
    setPaletteOpen(true);
  };

  const runCommand = (command: Command) => {
    setPaletteOpen(false);
    command.run();
  };

  const onPaletteKey = (event: KeyboardEvent) => {
    const results = paletteResults();
    if (event.key === "Escape") {
      setPaletteOpen(false);
      return;
    }
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setPaletteIndex((value) => (results.length === 0 ? 0 : (value + 1) % results.length));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setPaletteIndex((value) => (results.length === 0 ? 0 : (value - 1 + results.length) % results.length));
    } else if (event.key === "Enter") {
      event.preventDefault();
      const command = results[paletteIndex()];
      if (command) runCommand(command);
    }
  };

  createEffect(() => {
    if (paletteOpen()) queueMicrotask(() => paletteInput?.focus());
  });

  createEffect(() => {
    paletteQuery();
    setPaletteIndex(0);
  });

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
      prepareTab(next);
    };
    window.addEventListener("hashchange", onHash);
    onCleanup(() => window.removeEventListener("hashchange", onHash));
    syncHash(tab());

    // 快捷键：/ 聚焦当前页搜索；Cmd/Ctrl+K 打开命令面板；Esc 关闭抽屉。
    const onShortcut = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        paletteOpen() ? setPaletteOpen(false) : openPalette();
        return;
      }
      if (event.key === "Escape") {
        if (paletteOpen()) setPaletteOpen(false);
        if (sidebarOpen()) setSidebarOpen(false);
        return;
      }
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
    prepareTab(tab());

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
        // 只保留聚合摘要；完整连接数组仅在 Connections tab 活跃时持有。
        setConnSummary(summarizeConnections(list));
        setConnPeaks((prev) => {
          const next = [...prev, { t: Math.floor(Date.now() / 1000), n: list.length }];
          return next.length > MAX_PEAKS ? next.slice(next.length - MAX_PEAKS) : next;
        });
        if (tab() === "connections") setConnections(list);
        else if (connections().length > 0) setConnections([]);
      },
      log: (data) => {
        if (tab() !== "logs") return;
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

  const activeGroup = () => TABS.find((item) => item.id === tab())?.group ?? "overview";
  const tabLabel = (id: Tab) => t(TABS.find((item) => item.id === id)?.key ?? `tab.${id}`);

  return (
    <div class="app-shell">
      <a class="skip-link" href="#main">
        {t("skip.content")}
      </a>
      <div class="sidebar-scrim" classList={{ show: sidebarOpen() }} onClick={() => setSidebarOpen(false)} aria-hidden="true" />
      <aside class="sidebar" classList={{ open: sidebarOpen() }} aria-label={t("nav.sidebar")}>
        <div class="sidebar-brand">
          <span class="brand-mark" aria-hidden="true">
            M
          </span>
          <div class="sidebar-brand-text">
            <strong>Mirage</strong>
            <span>{t("nav.console")}</span>
          </div>
          <button type="button" class="sidebar-close icon-btn" aria-label={t("nav.closeSidebar")} onClick={() => setSidebarOpen(false)}>
            <Icon name="close" size={16} />
          </button>
        </div>
        <nav class="side-nav" role="tablist" aria-label={t("nav.sidebar")} aria-orientation="vertical">
          <For each={NAV_GROUPS}>
            {(group) => (
              <div class="nav-group">
                <div class="nav-group-label">{t(group.key)}</div>
                <For each={visibleTabs().filter((item) => item.group === group.id)}>
                  {(item, index) => (
                    <button
                      id={`tab-${item.id}`}
                      type="button"
                      role="tab"
                      class="nav-item"
                      classList={{ active: tab() === item.id }}
                      aria-selected={tab() === item.id}
                      tabindex={tab() === item.id ? 0 : -1}
                      onClick={() => requestTab(item.id)}
                      onKeyDown={(event) => onTabKeydown(event, index())}
                      title={t(item.key)}
                    >
                      <Icon name={item.icon} size={16} />
                      <span>{t(item.key)}</span>
                      <Show when={tab() === item.id}>
                        <span class="nav-active-mark" aria-hidden="true" />
                      </Show>
                    </button>
                  )}
                </For>
              </div>
            )}
          </For>
        </nav>
        <div class="sidebar-foot">
          <div class="sidebar-status">
            <span class="dot" classList={{ on: !!meta() }} />
            <span class="ellipsis">{meta() ? `${meta()?.kind} ${meta()?.version}` : t("app.connecting")}</span>
          </div>
          <div class="sidebar-meta">
            <Show when={overview()?.mode}>
              <span class="muted">{t("nav.mode")}: {overview()?.mode}</span>
            </Show>
            <Show when={props.user}>
              <span class="user-chip" title={props.user}>
                <Icon name="users" size={13} />
                {props.user}
              </span>
            </Show>
          </div>
        </div>
      </aside>

      <div class="app-body">
        <header class="topbar">
          <button type="button" class="topbar-menu icon-btn" aria-label={t("nav.openSidebar")} onClick={() => setSidebarOpen(true)}>
            <Icon name="menu" size={16} />
          </button>
          <div class="crumb" aria-label={t("nav.breadcrumb")}>
            <span class="crumb-brand">Mirage</span>
            <span class="crumb-sep">/</span>
            <span class="crumb-group">{t(GROUP_LABEL_KEY(activeGroup()))}</span>
            <span class="crumb-sep">/</span>
            <strong>{tabLabel(tab())}</strong>
          </div>
          <div class="topbar-actions">
            <button type="button" class="topbar-search" onClick={openPalette} title={t("nav.search")}>
              <Icon name="search" size={14} />
              <span class="topbar-search-label">{t("nav.search")}</span>
              <kbd>⌘K</kbd>
            </button>
            <span class="kernel-chip" title={meta() ? `${meta()?.kind} ${meta()?.version}` : t("app.connecting")}>
              <span class="dot" classList={{ on: !!meta() }} />
              <span class="kernel-chip-text">{meta() ? `${meta()?.kind} ${meta()?.version}` : t("app.connecting")}</span>
              <Show when={overview()?.mode}>
                <span class="kernel-mode">{t(`overview.mode.${overview()?.mode}`, undefined) !== `overview.mode.${overview()?.mode}` ? t(`overview.mode.${overview()?.mode}`) : overview()?.mode}</span>
              </Show>
            </span>
            <div class="segmented topbar-seg" role="group" aria-label={t("action.theme")}>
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
            <div class="segmented segmented-lang topbar-seg" role="group" aria-label={t("action.lang")}>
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
            <Show when={props.user}>
              <span class="topbar-user user-chip" title={props.user}>
                <Icon name="users" size={13} />
                <span class="ellipsis">{props.user}</span>
              </span>
              <button type="button" class="icon-btn topbar-logout" aria-label={t("action.logout")} title={t("action.logout")} onClick={props.onLogout}>
                <Icon name="logout" size={15} />
              </button>
            </Show>
          </div>
        </header>

        <ToastHost />
        <Show when={error()}>
          <div class="error-banner" role="alert">
            {error()}
          </div>
        </Show>
        <Show when={isXray()}>
          <div class="notice app-notice">{t("notice.xray")}</div>
        </Show>
        <main class="app-main" id="main" tabindex="-1">
          <Show when={tab() === "overview"}>
            <OverviewPage
              meta={meta()}
              overview={overview()}
              points={points()}
              memory={memoryPoints()}
              connPeaks={connPeaks()}
              connSummary={connSummary()}
              egress={egress()}
              topRules={topRuleList()}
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
      </div>

      <Show when={paletteOpen()}>
        <div class="command-backdrop" onClick={(event) => event.target === event.currentTarget && setPaletteOpen(false)}>
          <div class="command-palette" role="dialog" aria-modal="true" aria-label={t("nav.paletteTitle")}>
            <div class="command-search">
              <Icon name="search" size={15} />
              <input
                ref={paletteInput}
                value={paletteQuery()}
                placeholder={t("nav.palettePlaceholder")}
                aria-label={t("nav.palettePlaceholder")}
                onInput={(event) => setPaletteQuery(event.currentTarget.value)}
                onKeyDown={onPaletteKey}
              />
              <kbd>Esc</kbd>
            </div>
            <div class="command-results" role="listbox" aria-label={t("nav.paletteTitle")}>
              <For each={paletteResults()}>
                {(command, index) => (
                  <button
                    type="button"
                    class="command-item"
                    classList={{ active: paletteIndex() === index() }}
                    role="option"
                    aria-selected={paletteIndex() === index()}
                    onMouseEnter={() => setPaletteIndex(index())}
                    onClick={() => runCommand(command)}
                  >
                    <Icon name={command.icon} size={15} />
                    <span class="command-label">{command.label}</span>
                    <span class="command-hint">{command.hint}</span>
                  </button>
                )}
              </For>
              <Show when={paletteResults().length === 0}>
                <div class="command-empty">{t("nav.paletteEmpty")}</div>
              </Show>
            </div>
            <div class="command-foot">
              <span>↑↓ {t("nav.paletteNavigate")}</span>
              <span>↵ {t("nav.paletteOpen")}</span>
              <span>Esc {t("nav.paletteClose")}</span>
            </div>
          </div>
        </div>
      </Show>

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
