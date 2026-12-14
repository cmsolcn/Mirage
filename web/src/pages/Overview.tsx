import { createMemo, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import { api, type Connection, type MemoryPoint, type Meta, type Overview, type Proxy, type Rule, type SyncReport, type TagStat, type TrafficPoint } from "../api";
import { fmtRate, fmtTime, fmtTotal, fmtUptime, ruleZh } from "../format";
import { t } from "../i18n";
import { Badge, Button, EmptyState, MiniList, StatCard, Widget, toast } from "../components/ui";
import { MemoryChart, TrafficChart } from "../components/charts";
import Donut from "../components/Donut";

export interface ConnPeak {
  t: number;
  n: number;
}

export default function OverviewPage(props: {
  meta: Meta | null;
  overview: Overview | null;
  points: TrafficPoint[];
  memory: MemoryPoint[];
  connPeaks: ConnPeak[];
  connections: Connection[];
  proxies: Proxy[];
  rules: Rule[];
  tags: TagStat[];
  onRefresh: () => void;
}) {
  const [delayOverride, setDelayOverride] = createSignal<Record<string, number>>({});
  const [testing, setTesting] = createSignal(false);
  const [syncReport, setSyncReport] = createSignal<SyncReport | null>(null);
  const [syncBusy, setSyncBusy] = createSignal(false);
  const [syncError, setSyncError] = createSignal("");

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
  onMount(() => {
    loadSync();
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

  const topRules = createMemo(() =>
    props.rules
      .slice()
      .sort((a, b) => b.hit_count - a.hit_count)
      .slice(0, 5)
      .filter((rule) => rule.hit_count > 0),
  );

  const egress = createMemo(() => {
    const group = props.proxies.find((proxy) => proxy.name === "PROXY" && proxy.group);
    return group?.now ?? "";
  });
  const egressNode = createMemo(() => props.proxies.find((proxy) => proxy.name === egress() && !proxy.group));
  const delay = createMemo(() => {
    const override = delayOverride()[egress()];
    if (override !== undefined) return override;
    const node = egressNode();
    return node && node.delay > 0 ? node.delay : 0;
  });

  const uptimeSeconds = () => {
    if (!props.meta?.started_at) return 0;
    return Math.max(0, (Date.now() - Date.parse(props.meta.started_at)) / 1000);
  };

  const trafficSpark = () => props.points.slice(-40).map((point) => point.up);
  const downSpark = () => props.points.slice(-40).map((point) => point.down);
  const memorySpark = () => props.memory.slice(-40).map((point) => point.inuse);
  const connSpark = () => props.connPeaks.slice(-40).map((peak) => peak.n);

  const networkSegments = createMemo(() => {
    let tcp = 0;
    let udp = 0;
    let other = 0;
    for (const connection of props.connections) {
      const network = (connection.network ?? "").toLowerCase();
      if (network === "tcp") tcp += 1;
      else if (network === "udp") udp += 1;
      else other += 1;
    }
    return [
      { label: t("overview.network.tcp"), value: tcp, color: "var(--down)" },
      { label: t("overview.network.udp"), value: udp, color: "var(--up)" },
      { label: t("overview.network.other"), value: other, color: "var(--text-subtle)" },
    ];
  });

  const hotProxies = createMemo(() => {
    const rows = new Map<string, { count: number; up: number; down: number }>();
    for (const connection of props.connections) {
      const chains = connection.chains ?? [];
      const name = chains.length > 0 ? chains[chains.length - 1] : connection.rule ?? "-";
      const row = rows.get(name) ?? { count: 0, up: 0, down: 0 };
      row.count += 1;
      row.up += connection.upload_speed ?? 0;
      row.down += connection.download_speed ?? 0;
      rows.set(name, row);
    }
    return [...rows.entries()]
      .map(([name, row]) => ({ name, ...row }))
      .sort((a, b) => b.count - a.count)
      .slice(0, 5);
  });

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
          <Button variant="ghost" size="sm" icon="refresh" onClick={props.onRefresh}>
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
          value={props.overview?.connections ?? 0}
          icon="connections"
          tone="var(--brand)"
          spark={connSpark()}
          sparkTone="var(--brand)"
        />
        <StatCard
          label={t("overview.card.memory")}
          value={fmtTotal(memoryInuse())}
          sub={memoryLimit() > 0 ? ` / ${fmtTotal(memoryLimit())}` : undefined}
          icon="memory"
          tone="var(--memory)"
          spark={memorySpark()}
          sparkTone="var(--memory)"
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
          span={8}
        >
          <TrafficChart points={props.points} height={252} />
        </Widget>
        <Widget
          title={t("overview.chart.memory")}
          hint={t("overview.chart.memoryHint", { limit: memoryLimit() > 0 ? fmtTotal(memoryLimit()) : "—" })}
          span={4}
        >
          <Show
            when={props.memory.length > 1}
            fallback={<EmptyState icon="memory" title={t("app.connecting")} />}
          >
            <MemoryChart points={props.memory} limit={memoryLimit()} height={252} />
          </Show>
        </Widget>

        <Widget title={t("overview.chart.connTrend")} hint={t("overview.chart.connHint", { n: props.connPeaks.length })} span={4}>
          <Show when={props.connPeaks.length > 1} fallback={<EmptyState icon="connections" title={t("app.connecting")} />}>
            <svg width="100%" height="120" viewBox="0 0 240 120" preserveAspectRatio="none" aria-hidden="true">
              <path
                d={connArea(props.connPeaks)}
                class="trend-area"
              />
              <path
                d={connPolyline(props.connPeaks)}
                fill="none"
                stroke="var(--brand)"
                stroke-width="1.6"
              />
            </svg>
          </Show>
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
          <Widget title={t("overview.donut.network")} hint={`${props.connections.length} ${t("overview.donut.center")}`} span={4}>
            <Donut segments={networkSegments()} centerLabel={t("overview.donut.center")} centerValue={props.connections.length} />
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
            <div class="latency" classList={{ good: latencyTone() === "good", mid: latencyTone() === "mid", bad: latencyTone() === "bad" }}>
              <span style={`font-size:${delay() > 0 ? "26px" : "14px"};font-weight:${delay() > 0 ? 650 : 500};opacity:${delay() > 0 ? 1 : 0.8}`}>
                {delay() > 0 ? `${delay()} ms` : t("overview.latency.none")}
              </span>
            </div>
            <div class="actions" style="margin-top:10px">
              <Button size="sm" icon="gauge" disabled={!egress() || testing()} onClick={testDelay}>
                {t("overview.latency.test")}
              </Button>
            </div>
          </Widget>
        </Show>

        <Widget title={t("overview.info")} span={isXray() ? 12 : 8}>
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

/** 连接数趋势走向（相对坐标）。 */
function connPoints(peaks: ConnPeak[]): Array<[number, number]> {
  const width = 240;
  const height = 110;
  const sample = peaks.slice(-60);
  if (sample.length === 0) return [];
  const max = Math.max(...sample.map((peak) => peak.n), 1) * 1.35;
  const step = sample.length > 1 ? width / (sample.length - 1) : width;
  return sample.map((peak, index) => [
    Number((index * step).toFixed(1)),
    Number((height - (peak.n / max) * (height - 12) - 6).toFixed(1)),
  ]);
}

function connPolyline(peaks: ConnPeak[]): string {
  const points = connPoints(peaks);
  return points
    .map(([x, y], index) => `${index === 0 ? "M" : "L"}${x},${y}`)
    .join(" ");
}

function connArea(peaks: ConnPeak[]): string {
  const points = connPoints(peaks);
  if (points.length === 0) return "";
  const first = points[0];
  const last = points[points.length - 1];
  return `M${first[0]},110 L${points.map(([x, y]) => `${x},${y}`).join(" L")} L${last[0]},110 Z`;
}

