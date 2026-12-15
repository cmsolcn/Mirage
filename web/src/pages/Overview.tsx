import { createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { api, type Meta, type Overview, type Proxy, type Rule, type SyncReport, type TagStat, type TrafficPoint } from "../api";
import type { ConnSummary, EgressSummary } from "../summary";
import { fmtRate, fmtTime, fmtTotal, fmtUptime, ruleZh } from "../format";
import { t } from "../i18n";
import { Badge, Button, EmptyState, MiniList, Select, StatCard, Widget, toast } from "../components/ui";
import { ConnectionsChart, TrafficChart } from "../components/charts";
import Donut from "../components/Donut";
import { PROXY_MODES, groupEgress, resolveProxySelector, type ProxyMode } from "../proxy-utils";

export interface ConnPeak {
  t: number;
  n: number;
}

export default function OverviewPage(props: {
  meta: Meta | null;
  overview: Overview | null;
  points: TrafficPoint[];
  connPeaks: ConnPeak[];
  connSummary: ConnSummary;
  egress: EgressSummary;
  topRules: Rule[];
  tags: TagStat[];
  onRefresh: () => void;
}) {
  const [delayOverride, setDelayOverride] = createSignal<Record<string, number>>({});
  const [testing, setTesting] = createSignal(false);
  const [syncReport, setSyncReport] = createSignal<SyncReport | null>(null);
  const [syncBusy, setSyncBusy] = createSignal(false);
  const [syncError, setSyncError] = createSignal("");
  const [proxies, setProxies] = createSignal<Proxy[]>([]);
  const [modeBusy, setModeBusy] = createSignal(false);
  const [nodeBusy, setNodeBusy] = createSignal(false);

  const syncState = () => syncReport()?.state;
  const syncTone = (): "neutral" | "ok" | "warn" | "danger" => {
    const result = syncState()?.last_result ?? "";
    if (result === "ok" || result === "no-op") return "ok";
    if (result === "no-reload") return "warn";
    if (["rolled-back", "invalid", "source-unavailable", "io-error", "env-error", "config-error", "error"].includes(result)) {
      return "danger";
    }
    return "neutral";
  };
  const syncResultLabel = () => {
    const result = syncState()?.last_result;
    if (!result) return t("overview.sync.result.unknown");
    const key = `overview.sync.result.${result}`;
    const label = t(key, undefined);
    return label === key ? result : label;
  };
  const loadSync = () => {
    api
      .syncStatus()
      .then((rep) => {
        setSyncReport(rep);
        setSyncError("");
      })
      .catch((err: unknown) => setSyncError(String(err)));
  };
  const runSync = async () => {
    setSyncBusy(true);
    setSyncError("");
    try {
      const out = await api.runSync();
      setSyncReport(out.status);
      const code = out.result.exit_code;
      if (code === 0) toast(t("overview.sync.runOk"), "ok");
      else if (code === 75) toast(t("overview.sync.runWarn", { code }), "default");
      else toast(t("overview.sync.runFail", { code }), "danger");
    } catch (err) {
      setSyncError(String(err));
      toast(t("overview.sync.runError"), "danger");
    } finally {
      setSyncBusy(false);
      loadSync();
    }
  };
  const loadProxies = () => {
    if (isXray()) return;
    api.proxies().then(setProxies).catch(() => setProxies([]));
  };
  onMount(() => {
    loadSync();
    loadProxies();
    const offline = typeof window !== "undefined" && new URLSearchParams(window.location.search).has("offline");
    const timer = offline ? undefined : window.setInterval(() => {
      if (!syncBusy()) loadSync();
    }, 15000);
    onCleanup(() => {
      if (timer) window.clearInterval(timer);
    });
  });

  const isXray = () => props.meta?.kind === "xray";
  const mode = () => props.overview?.mode ?? "";
  const modeLabel = () => (mode() ? t(`overview.mode.${mode()}`, undefined) !== `overview.mode.${mode()}` ? t(`overview.mode.${mode()}`) : mode() : "-");

  /** 快捷切换：PROXY selector 分组、成员来自 group.all（proxy-utils 纯函数）。 */
  const quick = createMemo(() => resolveProxySelector(proxies()));
  const quickEgress = createMemo(() => {
    const selector = quick();
    if (!selector) return "-";
    const { selected, final } = groupEgress(selector.group, proxies());
    if (!selected) return "-";
    return selected !== final ? `${selected} → ${final}` : final;
  });
  const quickOptions = () => (quick()?.members ?? []).map((member) => ({ value: member.name, label: member.name }));

  const switchMode = async (next: ProxyMode) => {
    if (modeBusy() || mode() === next) return;
    setModeBusy(true);
    try {
      await api.patchRuntime({ mode: next });
      toast(t("overview.quick.modeDone", { mode: t(`overview.mode.${next}`) }), "ok");
      props.onRefresh();
      loadProxies();
    } catch (err) {
      toast(t("overview.quick.modeFailed", { err: String(err) }), "danger");
    } finally {
      setModeBusy(false);
    }
  };

  const switchNode = async (name: string) => {
    const selector = quick();
    if (!selector || nodeBusy() || selector.group.now === name) return;
    setNodeBusy(true);
    try {
      await api.selectProxy(selector.group.name, name);
      toast(t("overview.quick.nodeDone", { name }), "ok");
      loadProxies();
      props.onRefresh();
    } catch (err) {
      toast(t("overview.quick.nodeFailed", { err: String(err) }), "danger");
    } finally {
      setNodeBusy(false);
    }
  };

  const refreshAll = () => {
    props.onRefresh();
    loadSync();
    loadProxies();
  };

  const topRules = () => props.topRules;

  const egress = () => props.egress.name;
  const delay = createMemo(() => {
    const override = delayOverride()[egress()];
    return override !== undefined ? override : props.egress.delay;
  });

  const uptimeSeconds = () => {
    if (!props.meta?.started_at) return 0;
    return Math.max(0, (Date.now() - Date.parse(props.meta.started_at)) / 1000);
  };

  const trafficSpark = () => props.points.slice(-40).map((point) => point.up);
  const downSpark = () => props.points.slice(-40).map((point) => point.down);
  const connSpark = () => props.connPeaks.slice(-40).map((peak) => peak.n);

  const networkSegments = createMemo(() => [
    { label: t("overview.network.tcp"), value: props.connSummary.tcp, color: "var(--chart-cat-1)" },
    { label: t("overview.network.udp"), value: props.connSummary.udp, color: "var(--chart-cat-5)" },
    { label: t("overview.network.other"), value: props.connSummary.other, color: "var(--chart-disabled)" },
  ]);

  const hotProxies = () => props.connSummary.topProxies;
  const connTotal = () => props.connSummary.total || props.overview?.connections || 0;

  const memoryInuse = () => props.overview?.memory_inuse ?? 0;
  const memoryLimit = () => props.overview?.memory_limit ?? 0;

  const testDelay = async () => {
    if (!egress() || testing()) return;
    setTesting(true);
    try {
      const result = await api.testDelay(egress());
      if (!result.error) {
        setDelayOverride({ ...delayOverride(), [egress()]: result.delay });
      }
    } catch {
      /* 测速失败保留旧值 */
    } finally {
      setTesting(false);
    }
  };

  const latencyTone = () => {
    const value = delay();
    if (value <= 0) return "";
    if (value < 100) return "good";
    if (value < 300) return "mid";
    return "bad";
  };

  return (
    <div class="page">
      <div class="page-head">
        <div>
          <h2>{t("overview.title")}</h2>
          <div class="sub">
            {t("overview.subtitle", {
              kind: props.meta?.kind ?? "-",
              version: props.meta?.version ?? "-",
              mode: modeLabel(),
            })}
          </div>
        </div>
        <div class="actions">
          <Button variant="ghost" size="sm" icon="refresh" onClick={refreshAll}>
            {t("overview.refresh")}
          </Button>
        </div>
      </div>

      <div class="status-strip">
        <span class="status-item">
          <span class="dot on" />
          <span class="label">{t("overview.status.kernel")}</span>
          <span class="value">
            {props.meta ? `${props.meta.kind} ${props.meta.version}` : t("app.connecting")}
          </span>
        </span>
        <span class="status-sep" />
        <span class="status-item">
          <span class="label">{t("overview.status.mode")}</span>
          <Badge tone="brand">{modeLabel()}</Badge>
        </span>
        <span class="status-sep" />
        <span class="status-item">
          <span class="label">{t("overview.status.uptime")}</span>
          <span class="value">{fmtUptime(uptimeSeconds())}</span>
        </span>
        <span class="status-sep" />
        <span class="status-item">
          <span class="label">{t("overview.status.controller")}</span>
          <span class="value status-online">
            <span class="dot on" />
            {props.overview ? t("overview.online") : t("overview.offline")}
          </span>
        </span>
        <Show when={!isXray()}>
          <span class="status-sep" />
          <span class="status-item">
            <span class="label">{t("overview.status.egress")}</span>
            <span class="value mono">{egress() || "-"}</span>
          </span>
        </Show>
      </div>

      <div class="stat-grid">
        <StatCard
          label={t("overview.card.up")}
          value={fmtRate(props.points[props.points.length - 1]?.up ?? 0)}
          icon="up"
          tone="var(--up)"
          spark={trafficSpark()}
          sparkTone="var(--up)"
        />
        <StatCard
          label={t("overview.card.down")}
          value={fmtRate(props.points[props.points.length - 1]?.down ?? 0)}
          icon="down"
          tone="var(--down)"
          spark={downSpark()}
          sparkTone="var(--down)"
        />
        <StatCard
          label={t("overview.card.upTotal")}
          value={fmtTotal(props.overview?.up_total ?? 0)}
          icon="traffic"
          tone="var(--up)"
        />
        <StatCard
          label={t("overview.card.downTotal")}
          value={fmtTotal(props.overview?.down_total ?? 0)}
          icon="traffic"
          tone="var(--down)"
        />
        <StatCard
          label={t("overview.card.connections")}
          value={connTotal()}
          icon="connections"
          tone="var(--brand)"
          spark={connSpark()}
          sparkTone="var(--brand)"
        />
        <StatCard
          label={t("overview.card.memory")}
          value={fmtTotal(memoryInuse())}
          sub={t("overview.memoryNote")}
          icon="memory"
          tone="var(--memory)"
          title={`${t("overview.memoryNote")}${memoryLimit() > 0 ? ` · ${t("overview.memoryLimit", { limit: fmtTotal(memoryLimit()) })}` : ""}`}
        />
      </div>

      <div class="widget-grid">
        <Widget
          title={t("overview.sync.title")}
          hint={t("overview.sync.hint")}
          span={12}
          actions={
            <>
              <Button size="sm" variant="ghost" icon="refresh" disabled={syncBusy()} onClick={() => loadSync()}>
                {t("overview.sync.refresh")}
              </Button>
              <Show
                when={syncReport()?.can_run}
                fallback={<span class="muted small">{t("overview.sync.notConfigured")}</span>}
              >
                <Button
                  size="sm"
                  variant="brand"
                  icon="play"
                  disabled={syncBusy() || !!syncReport()?.running}
                  onClick={() => void runSync()}
                >
                  {syncBusy() || syncReport()?.running ? t("overview.sync.running") : t("overview.sync.run")}
                </Button>
              </Show>
            </>
          }
        >
          <Show when={syncError()}>
            <div class="error-banner" role="alert">{syncError()}</div>
          </Show>
          <Show
            when={syncReport()?.available && syncState()}
            fallback={
              <EmptyState
                icon="refresh"
                title={syncReport()?.error || t("overview.sync.unavailable")}
                hint={t("overview.sync.unavailableHint")}
              />
            }
          >
            <div class="sync-grid">
              <div class="kv">
                <span class="k">{t("overview.sync.result")}</span>
                <span class="v"><Badge tone={syncTone()}>{syncResultLabel()}</Badge></span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.lastAttempt")}</span>
                <span class="v mono">{syncState()?.last_attempt_at ? fmtTime(syncState()!.last_attempt_at!) : t("overview.sync.never")}</span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.lastSuccess")}</span>
                <span class="v mono">{syncState()?.last_success_at ? fmtTime(syncState()!.last_success_at!) : t("overview.sync.never")}</span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.nodes")}</span>
                <span class="v">{syncState()?.proxy_count ?? 0}</span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.configSha")}</span>
                <span class="v mono">{syncState()?.last_config_sha256 ? syncState()!.last_config_sha256!.slice(0, 12) : "-"}</span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.lastGood")}</span>
                <span class="v mono">{syncState()?.last_good_sha256 ? syncState()!.last_good_sha256!.slice(0, 12) : "-"}</span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.pending")}</span>
                <span class="v">
                  <Badge tone={syncState()?.reload_pending ? "warn" : "neutral"}>
                    {syncState()?.reload_pending ? t("overview.sync.pendingYes") : t("overview.sync.pendingNo")}
                  </Badge>
                </span>
              </div>
              <div class="kv">
                <span class="k">{t("overview.sync.stateDir")}</span>
                <span class="v mono ellipsis" title={syncReport()?.state_dir}>{syncReport()?.state_dir || "-"}</span>
              </div>
            </div>
            <Show when={syncState()?.last_error}>
              <div class="sync-error" role="status">{syncState()!.last_error}</div>
            </Show>
            <Show when={syncReport()?.last_run}>
              <div class="muted small sync-last-run">
                {t("overview.sync.lastRun", { code: syncReport()!.last_run!.exit_code, ms: syncReport()!.last_run!.duration_ms })}
                <Show when={syncReport()!.last_run!.error}> · {syncReport()!.last_run!.error}</Show>
              </div>
            </Show>
          </Show>
        </Widget>

        <Widget
          title={t("overview.chart.flow")}
          hint={t("overview.chart.flowHint", { sec: 120 })}
          span={isXray() ? 12 : 8}
        >
          <TrafficChart points={props.points} height={112} />
        </Widget>
        <Show when={!isXray()}>
          <Widget title={t("overview.quick.title")} hint={t("overview.quick.hint")} span={4}>
            <div class="quick-switch">
              <div class="quick-row">
                <span class="quick-label">{t("overview.quick.mode")}</span>
                <div class="option-row">
                  <For each={PROXY_MODES}>
                    {(item) => (
                      <button
                        type="button"
                        class="option-card"
                        aria-pressed={mode() === item}
                        disabled={modeBusy()}
                        onClick={() => void switchMode(item)}
                      >
                        {t(`overview.mode.${item}`)}
                      </button>
                    )}
                  </For>
                </div>
              </div>
              <div class="quick-row">
                <div class="quick-label-row">
                  <span class="quick-label">{t("overview.quick.node")}</span>
                  <span class="quick-egress">
                    {t("overview.quick.egress")}: <b>{quickEgress()}</b>
                  </span>
                </div>
                <Show when={quick()} fallback={<p class="quick-hint">{t("overview.quick.unavailable")}</p>}>
                  <Select
                    value={quick()!.group.now ?? ""}
                    options={quickOptions()}
                    disabled={nodeBusy()}
                    ariaLabel={t("overview.quick.node")}
                    onChange={(name) => void switchNode(name)}
                  />
                </Show>
                <p class="quick-hint">{t("overview.quick.nodeHint")}</p>
              </div>
            </div>
          </Widget>
        </Show>

        <Widget
          title={t("overview.chart.connTrend")}
          hint={t("overview.chart.connHint", { n: Math.min(40, props.connPeaks.length) })}
          span={4}
        >
          <ConnectionsChart points={props.connPeaks} height={168} />
        </Widget>

        <Show
          when={!isXray()}
          fallback={
            <Widget title={t("overview.xrayTags")} hint={t("overview.xrayTagsHint")} span={8}>
              <Show when={props.tags.length > 0} fallback={<EmptyState icon="logs" title={t("overview.xrayTags")} />}>
                <table class="data-table">
                  <thead>
                    <tr>
                      <th>{t("overview.xrayTags")}</th>
                      <th>{t("overview.network.tcp")}</th>
                      <th class="num">↑</th>
                      <th class="num">↓</th>
                    </tr>
                  </thead>
                  <tbody>
                    <For each={props.tags}>
                      {(tag) => (
                        <tr>
                          <td class="mono ellipsis">{tag.tag}</td>
                          <td>
                            <Badge tone="neutral">{tag.kind}</Badge>
                          </td>
                          <td class="num">{fmtTotal(tag.up)}</td>
                          <td class="num">{fmtTotal(tag.down)}</td>
                        </tr>
                      )}
                    </For>
                  </tbody>
                </table>
              </Show>
            </Widget>
          }
        >
          <Widget title={t("overview.donut.network")} hint={t("overview.donut.hint")} span={4}>
            <Donut segments={networkSegments()} centerLabel={t("overview.donut.center")} centerValue={connTotal()} />
          </Widget>
          <Widget title={t("overview.hotProxies")} hint={t("overview.hotProxiesHint")} span={4}>
            <Show when={hotProxies().length > 0} fallback={<EmptyState icon="proxies" title={t("overview.empty.connections")} />}>
              <MiniList>
                <For each={hotProxies()}>
                  {(row) => (
                    <div class="mini-row">
                      <Badge tone="brand">{row.count}</Badge>
                      <span class="name mono">{row.name}</span>
                      <span class="num small">↑{fmtRate(row.up)}</span>
                      <span class="num small">↓{fmtRate(row.down)}</span>
                    </div>
                  )}
                </For>
              </MiniList>
            </Show>
          </Widget>
        </Show>

        <Show when={!isXray()}>
          <Widget title={t("overview.topRules")} hint={t("overview.topRulesHint")} span={4}>
          <Show when={topRules().length > 0} fallback={<EmptyState icon="rules" title={t("overview.topRulesEmpty")} />}>
            <MiniList>
              <For each={topRules()}>
                {(rule) => (
                  <div class="mini-row">
                    <span class="ellipsis" title={rule.payload}>{ruleZh(rule.type, rule.payload)}</span>
                    <Badge>{rule.proxy}</Badge>
                    <span class="num muted">{rule.hit_count}</span>
                  </div>
                )}
              </For>
            </MiniList>
          </Show>
        </Widget>

        <Widget title={t("overview.latency.title")} hint={egress() || "-"} span={4}>
            <div class="latency-body">
              <div class="latency" classList={{ good: latencyTone() === "good", mid: latencyTone() === "mid", bad: latencyTone() === "bad" }}>
                <span style={`font-size:${delay() > 0 ? "26px" : "14px"};font-weight:${delay() > 0 ? 650 : 500};opacity:${delay() > 0 ? 1 : 0.8}`}>
                  {delay() > 0 ? `${delay()} ms` : t("overview.latency.none")}
                </span>
              </div>
              <div class="actions">
                <Button size="sm" icon="gauge" disabled={!egress() || testing()} onClick={testDelay}>
                  {t("overview.latency.test")}
                </Button>
              </div>
            </div>
          </Widget>
        </Show>

        <Widget title={t("overview.info")} span={isXray() ? 12 : 4}>
          <div class="kv-grid">
            <div class="kv">
              <span class="k">{t("overview.status.kernel")}</span>
              <span class="v">{props.meta ? `${props.meta.kind} ${props.meta.version}` : "-"}</span>
            </div>
            <div class="kv">
              <span class="k">{t("overview.status.mode")}</span>
              <span class="v">{modeLabel()}</span>
            </div>
            <div class="kv">
              <span class="k">{t("overview.info.memory")}</span>
              <span class="v">
                {fmtTotal(memoryInuse())}
                {memoryLimit() > 0 ? ` / ${fmtTotal(memoryLimit())}` : ""}
              </span>
            </div>
            <div class="kv">
              <span class="k">{t("overview.info.uptime")}</span>
              <span class="v">{fmtUptime(uptimeSeconds())}</span>
            </div>
            <div class="kv">
              <span class="k">{t("overview.info.controller")}</span>
              <span class="v mono">{props.overview ? t("overview.online") : t("overview.offline")}</span>
            </div>
          </div>
        </Widget>
      </div>
    </div>
  );
}
