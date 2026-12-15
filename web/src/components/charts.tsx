import { createEffect, createSignal, For, onCleanup, onMount, Show } from "solid-js";
import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";
import type { MemoryPoint, TrafficPoint } from "../api";
import { t } from "../i18n";

/* ==========================================================================
 * Kumo 风格图表基础设施（uPlot + 原生 SVG；不引入 ECharts/新依赖）
 * 参考 docs/kumo-reference.md：语义色/分类色、柔和渐变面积、平滑曲线、
 * 浅虚线水平网格、hover 十字线 + 跟随 tooltip、可交互图例、阈值参考线、加载骨架。
 * ========================================================================== */

/** 连接数趋势采样点。 */
export interface ConnPeak {
  t: number;
  n: number;
}

/** 解析 CSS 变量（canvas 不认 var()；支持 var() 嵌套引用）。 */
function resolveColor(value: string, depth = 0): string {
  const raw = value.trim();
  if (!raw || depth > 6) return raw;
  const match = /^var\(\s*(--[\w-]+)\s*(?:,\s*(.+))?\)$/.exec(raw);
  if (!match) return raw;
  const resolved = getComputedStyle(document.documentElement).getPropertyValue(match[1]).trim();
  return resolveColor(resolved || match[2] || "", depth + 1);
}

/** 读取图表 token（每次调用都取当前主题值，切主题后 redraw 即生效）。 */
function token(name: string, fallback: string): string {
  if (typeof document === "undefined") return fallback;
  return resolveColor(`var(${name})`) || fallback;
}

/** 给颜色加透明度（支持 #rgb/#rrggbb/rgb()/rgba()；其他格式原样返回）。 */
function withAlpha(color: string, alpha: number): string {
  const raw = color.trim();
  let m = /^#([0-9a-f]{3})$/i.exec(raw);
  if (m) {
    const [r, g, b] = m[1].split("").map((c) => parseInt(c + c, 16));
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
  }
  m = /^#([0-9a-f]{6})$/i.exec(raw);
  if (m) {
    const n = parseInt(m[1], 16);
    return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${alpha})`;
  }
  m = /^rgba?\(([^)]+)\)$/i.exec(raw);
  if (m) {
    const parts = m[1].split(/[,\s/]+/).filter(Boolean).slice(0, 3);
    if (parts.length === 3) return `rgba(${parts.join(", ")}, ${alpha})`;
  }
  return raw;
}

/** 漂亮刻度：步长取 1/2/5×10^n。 */
function niceSplits(min: number, max: number, count: number): number[] {
  const span = Math.max(max - min, 1e-9);
  const raw = span / count;
  const magnitude = Math.pow(10, Math.floor(Math.log10(raw)));
  const normalized = raw / magnitude;
  const step = (normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10) * magnitude;
  const start = Math.ceil(min / step) * step;
  const out: number[] = [];
  for (let value = start; value <= max + step * 1e-6; value += step) out.push(Number(value.toFixed(6)));
  return out;
}

/** 速率（B/s）格式化。 */
function rateLabel(value: number): string {
  if (value >= 1024 ** 3) return `${(value / 1024 ** 3).toFixed(1)} GB/s`;
  if (value >= 1024 * 1024) {
    const mb = value / (1024 * 1024);
    return `${mb >= 10 ? Math.round(mb) : mb.toFixed(1)} MB/s`;
  }
  if (value >= 1024) {
    const kb = value / 1024;
    return `${kb >= 10 ? Math.round(kb) : kb.toFixed(1)} KB/s`;
  }
  return `${Math.round(value)} B/s`;
}

/** 字节格式化（内存轴/上限/图例）。 */
function byteLabel(value: number): string {
  if (value >= 1024 ** 3) return `${(value / 1024 ** 3).toFixed(1)} GB`;
  if (value >= 1024 * 1024) {
    const mb = value / (1024 * 1024);
    return `${mb >= 10 ? Math.round(mb) : mb.toFixed(1)} MB`;
  }
  if (value >= 1024) return `${Math.round(value / 1024)} KB`;
  return `${Math.round(value)} B`;
}

/** 速率轴：按 KiB 取整步长，避免 2.0/3.9 KB/s 这类怪刻度。 */
function rateSplits(min: number, max: number): number[] {
  return niceSplits(min / 1024, max / 1024, 4).map((value) => value * 1024);
}

/** 字节轴：按 MiB/KiB 取整步长。 */
function byteSplits(min: number, max: number): number[] {
  if (max >= 1024 * 1024) return niceSplits(min / (1024 * 1024), max / (1024 * 1024), 4).map((v) => v * 1024 * 1024);
  if (max >= 1024) return niceSplits(min / 1024, max / 1024, 4).map((v) => v * 1024);
  return niceSplits(min, max, 4);
}

/** 整数轴（连接数）。 */
function countSplits(min: number, max: number): number[] {
  return [...new Set(niceSplits(min, max, 3).map((v) => Math.round(v)))];
}

const pad2 = (n: number) => String(n).padStart(2, "0");

/** 本地时钟（24h）。 */
function clock(seconds: number, withSeconds = true): string {
  const date = new Date(seconds * 1000);
  const hhmm = `${pad2(date.getHours())}:${pad2(date.getMinutes())}`;
  return withSeconds ? `${hhmm}:${pad2(date.getSeconds())}` : hhmm;
}

/** 时间轴刻度：按宽度自适应数量，并过滤掉贴边的标签避免裁切。 */
function timeSplits(self: uPlot, _axisIdx: number, min: number, max: number): number[] {
  const span = Math.max(1, max - min);
  const width = self.width || 640;
  const desired = width < 280 ? 3 : width < 520 ? 4 : 5;
  const steps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400, 21600, 43200, 86400];
  const step = steps.find((value) => span / value <= desired + 1) ?? Math.ceil(span / desired);
  const start = Math.ceil(min / step) * step;
  const margin = span * 0.035;
  const out: number[] = [];
  for (let value = start; value <= max + 1e-6; value += step) {
    if (value >= min + margin && value <= max - margin) out.push(value);
  }
  if (out.length === 0) out.push(min + span / 2);
  return out;
}

function timeValues(self: uPlot, splits: number[]): string[] {
  const span = (self.scales.x.max ?? 0) - (self.scales.x.min ?? 0);
  const withSeconds = span <= 180;
  let previous = "";
  return splits.map((split) => {
    const text = clock(split, withSeconds);
    if (text === previous) return "";
    previous = text;
    return text;
  });
}

const AXIS_FONT = '11px "Inter", ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif';
const GRID: uPlot.Axis.Grid = {
  show: true,
  stroke: () => token("--chart-grid", "rgba(15, 23, 42, 0.08)"),
  width: 1,
  dash: [3, 4],
};
const AXIS_BASE: Partial<uPlot.Axis> = {
  font: AXIS_FONT,
  stroke: () => token("--chart-axis", "#8a8a8a"),
  ticks: { show: false },
  border: { show: false },
  grid: { show: false },
};

function areaFill(u: uPlot, color: string): CanvasGradient | string {
  try {
    const top = u.bbox.top;
    const gradient = u.ctx.createLinearGradient(0, top, 0, top + u.bbox.height);
    gradient.addColorStop(0, withAlpha(color, 0.24));
    gradient.addColorStop(0.62, withAlpha(color, 0.08));
    gradient.addColorStop(1, withAlpha(color, 0));
    return gradient;
  } catch {
    return withAlpha(color, 0.12);
  }
}

function barFill(u: uPlot, color: string): CanvasGradient | string {
  try {
    const gradient = u.ctx.createLinearGradient(0, u.bbox.top, 0, u.bbox.top + u.bbox.height);
    gradient.addColorStop(0, withAlpha(color, 0.96));
    gradient.addColorStop(1, withAlpha(color, 0.7));
    return gradient;
  } catch {
    return withAlpha(color, 0.85);
  }
}

/** 内存上限参考线：虚线 + 右侧标签（Kumo thresholds 模式）。 */
function drawThreshold(u: uPlot, value: number, labelText: string): void {
  const y = u.valToPos(value, "y", true);
  const { left, top, width, height } = u.bbox;
  if (!Number.isFinite(y) || y < top || y > top + height) return;
  const ctx = u.ctx;
  const right = left + width;
  ctx.save();
  ctx.beginPath();
  ctx.setLineDash([4, 4]);
  ctx.lineWidth = 1;
  ctx.strokeStyle = token("--chart-threshold", "#d97706");
  ctx.moveTo(left, y);
  ctx.lineTo(right, y);
  ctx.stroke();
  ctx.setLineDash([]);
  if (labelText) {
    ctx.font = '500 10.5px "Inter", ui-sans-serif, system-ui, -apple-system, "Segoe UI", "PingFang SC", sans-serif';
    const textWidth = ctx.measureText(labelText).width;
    const boxW = textWidth + 10;
    const boxH = 16;
    const boxX = right - boxW;
    const boxY = y - top < 22 ? y + 4 : y - boxH - 4;
    ctx.fillStyle = withAlpha(token("--chart-surface", "#ffffff"), 0.86);
    ctx.beginPath();
    ctx.roundRect(boxX, boxY, boxW, boxH, 4);
    ctx.fill();
    ctx.fillStyle = token("--chart-threshold", "#d97706");
    ctx.textAlign = "left";
    ctx.textBaseline = "middle";
    ctx.fillText(labelText, boxX + 5, boxY + boxH / 2 + 0.5);
  }
  ctx.restore();
}

/** 系列定义：key 用于图例隐藏/高亮，label/format 为响应式 getter。 */
export interface ChartSeries {
  key: string;
  label: () => string;
  color: () => string;
  format: (value: number) => string;
  baseWidth?: number;
}

interface TimeChartProps {
  series: ChartSeries[];
  data: uPlot.AlignedData;
  xRange: () => [number, number];
  /** 依据当前隐藏系列计算 y 范围（隐藏后自动重算）。 */
  yRange: (hidden: ReadonlySet<string>) => [number, number];
  ySplits: (min: number, max: number) => number[];
  yFormat: (value: number) => string;
  currentValues: () => number[];
  height: number;
  bar?: boolean;
  threshold?: number;
  thresholdLabel?: string;
  toggleable?: boolean;
  ariaLabel?: string;
}

/** 通用时序图：折线/面积（平滑样条）或柱状；图例、十字线、跟随 tooltip 一体。 */
function TimeChart(props: TimeChartProps) {
  let hostEl!: HTMLDivElement;
  let plotEl!: HTMLDivElement;
  let chart: uPlot | undefined;
  let pointerInside = false;
  let themeObserver: MutationObserver | undefined;

  const [hidden, setHidden] = createSignal<ReadonlySet<string>>(new Set());
  const [hoverKey, setHoverKey] = createSignal<string | null>(null);
  const [tip, setTip] = createSignal<{ idx: number; left: number; top: number; flip: boolean; values: number[] } | null>(null);

  const isToggleable = () => props.toggleable ?? props.series.length > 1;

  const legendValue = (index: number): string => {
    const current = props.currentValues();
    const hover = tip();
    const series = props.series[index];
    if (!series) return "";
    if (hover && hover.values[index] !== undefined && !hidden().has(series.key)) {
      return series.format(hover.values[index]);
    }
    return series.format(current[index] ?? 0);
  };

  const updateTip = (u: uPlot) => {
    const idx = u.cursor.idx;
    const xs = u.data[0] as number[];
    if (idx == null || idx < 0 || idx >= xs.length || u.cursor.left == null || u.cursor.left < 0) {
      setTip(null);
      return;
    }
    const values = props.series.map((_, i) => Number((u.data[i + 1] as (number | null)[] | undefined)?.[idx] ?? 0));
    const plot = plotEl;
    if (!plot) return;
    const over = u.over.getBoundingClientRect();
    const box = plot.getBoundingClientRect();
    const x = over.left - box.left + u.cursor.left;
    const rawY = over.top - box.top + (u.cursor.top ?? 0);
    const visibleCount = props.series.filter((s) => !hidden().has(s.key)).length;
    const tipHalf = (26 + Math.max(1, visibleCount) * 21) / 2 + 6;
    const y = Math.min(Math.max(rawY, tipHalf), Math.max(tipHalf, props.height - tipHalf));
    setTip({ idx, left: x, top: y, flip: x > box.width * 0.62, values });
  };

  const applyHover = (key: string | null) => {
    // 已隐藏的系列不参与 hover 高亮，避免把可见系列误压暗。
    const target = key && !hidden().has(key) ? key : null;
    setHoverKey(target);
    if (!chart || props.bar || props.series.length < 2) return;
    props.series.forEach((series, i) => {
      const item = chart!.series[i + 1];
      if (!item) return;
      const base = series.baseWidth ?? 2;
      item.alpha = target && target !== series.key ? 0.22 : 1;
      item.width = target === series.key ? base + 0.9 : base;
    });
    chart.redraw();
  };

  const toggleSeries = (key: string) => {
    if (!isToggleable()) return;
    const next = new Set(hidden());
    if (next.has(key)) next.delete(key);
    else next.add(key);
    // 至少保留一个系列可见；点击最后一个可见系列时恢复全部（Kumo 图例隔离语义）。
    if (next.size >= props.series.length) next.clear();
    setHidden(next);
    if (chart) {
      props.series.forEach((series, i) => chart!.setSeries(i + 1, { show: !next.has(series.key) }));
      applyHover(key);
      chart.redraw();
    }
  };

  const create = () => {
    const width = hostEl.clientWidth || 600;
    const barPath = uPlot.paths.bars?.({ size: [0.62, 14, 2], align: 0, radius: [0.32, 0], gap: 1 });
    const splinePath = uPlot.paths.spline?.();
    const options: uPlot.Options = {
      width,
      height: props.height,
      padding: [10, 8, 0, 0],
      legend: { show: false },
      cursor: {
        show: true,
        x: true,
        y: false,
        drag: { x: false, y: false, setScale: false },
        points: props.bar
          ? { show: false }
          : {
              show: true,
              size: 9,
              width: 2,
              fill: (_u, seriesIdx) => props.series[seriesIdx - 1]?.color() ?? token("--chart-cat-1", "#4290f0"),
              stroke: () => token("--chart-surface", "#ffffff"),
            },
      },
      scales: {
        x: { time: true, auto: false, range: () => props.xRange() },
        y: { auto: false, range: () => props.yRange(hidden()) },
      },
      axes: [
        { ...AXIS_BASE, side: 2, size: 26, gap: 4, splits: timeSplits, values: timeValues, grid: { show: false } },
        {
          ...AXIS_BASE,
          side: 3,
          size: 64,
          gap: 6,
          splits: (_u, _axis, min, max) => props.ySplits(min, max),
          values: (_u, splits) => splits.map((value) => props.yFormat(value)),
          grid: GRID,
        },
      ],
      series: [
        {},
        ...props.series.map((series) => ({
          label: series.label(),
          stroke: () => series.color(),
          width: props.bar ? 0 : series.baseWidth ?? 2,
          fill: (u: uPlot) => (props.bar ? barFill(u, series.color()) : areaFill(u, series.color())),
          paths: props.bar ? barPath : splinePath,
          points: { show: false },
          spanGaps: true,
        })),
      ],
      hooks: {
        setCursor: [(u: uPlot) => updateTip(u)],
        draw: props.threshold && props.threshold > 0
          ? [(u: uPlot) => drawThreshold(u, props.threshold as number, props.thresholdLabel ?? "")]
          : [],
      },
    };
    chart = new uPlot(options, props.data, hostEl);

    const over = chart.over;
    const enter = () => {
      pointerInside = true;
    };
    const leave = () => {
      pointerInside = false;
      setTip(null);
    };
    over.addEventListener("mouseenter", enter);
    over.addEventListener("mouseleave", leave);
    onCleanup(() => {
      over.removeEventListener("mouseenter", enter);
      over.removeEventListener("mouseleave", leave);
    });
  };

  onMount(() => {
    create();
    const observer = new ResizeObserver(() => {
      if (chart && hostEl.clientWidth > 0) chart.setSize({ width: hostEl.clientWidth, height: props.height });
    });
    observer.observe(hostEl);
    if (typeof MutationObserver !== "undefined") {
      themeObserver = new MutationObserver(() => {
        if (!chart || !chart.root.isConnected) return;
        chart.redraw();
      });
      themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-accent", "style", "class"] });
    }
    onCleanup(() => {
      observer.disconnect();
      themeObserver?.disconnect();
      chart?.destroy();
      chart = undefined;
    });
  });

  // 数据更新：保持当前隐藏/图例状态，仅替换数据并重算范围。
  createEffect(() => {
    const next = props.data;
    if (!chart) return;
    chart.setData(next);
    if (pointerInside) updateTip(chart);
    else setTip(null);
  });

  // 文案/阈值变化（切换语言）时重绘 canvas 文本。
  createEffect(() => {
    props.series.forEach((series) => series.label());
    props.thresholdLabel;
    if (chart) chart.redraw();
  });

  const visibleSeries = () => props.series.filter((series) => !hidden().has(series.key));

  return (
    <div class="chart-host">
      <div class="chart-legend" role="group" aria-label={props.ariaLabel ?? t("chart.legend")}>
        <For each={props.series}>
          {(series, index) => (
            <Show
              when={isToggleable()}
              fallback={
                <span class="legend-item" title={`${series.label()} ${legendValue(index())}`}>
                  <i class="legend-swatch" style={`--swatch: ${series.color()}`} />
                  <span class="legend-label">{series.label()}</span>
                  <span class="legend-value">{legendValue(index())}</span>
                </span>
              }
            >
              <button
                type="button"
                class="legend-item legend-btn"
                classList={{ off: hidden().has(series.key), dim: hoverKey() !== null && hoverKey() !== series.key }}
                aria-pressed={!hidden().has(series.key)}
                aria-label={`${series.label()} ${legendValue(index())} · ${t("chart.toggleHint")}`}
                title={`${series.label()}: ${legendValue(index())} · ${t("chart.toggleHint")}`}
                onClick={() => toggleSeries(series.key)}
                onMouseEnter={() => applyHover(series.key)}
                onMouseLeave={() => applyHover(null)}
                onFocus={() => applyHover(series.key)}
                onBlur={() => applyHover(null)}
              >
                <i class="legend-swatch" style={`--swatch: ${series.color()}`} />
                <span class="legend-label">{series.label()}</span>
                <span class="legend-value">{legendValue(index())}</span>
              </button>
            </Show>
          )}
        </For>
        <Show when={!props.bar && props.threshold && props.threshold > 0}>
          <span class="legend-item legend-extra" title={props.thresholdLabel}>
            <i class="legend-swatch dashed" style="--swatch: var(--chart-threshold)" />
            <span class="legend-label">{props.thresholdLabel}</span>
          </span>
        </Show>
      </div>
      <div class="chart-plot" ref={plotEl} role="img" aria-label={props.ariaLabel ?? t("chart.legend")}>
        <div class="chart-canvas" ref={hostEl} />
        <Show when={tip()}>
          {(state) => (
            <div
              class="chart-tip"
              classList={{ flip: state().flip }}
              style={`left: ${state().left}px; top: ${state().top}px`}
            >
              <div class="chart-tip-time">{clock((props.data[0] as number[])[state().idx] ?? 0)}</div>
              <For each={visibleSeries()}>
                {(series) => {
                  const i = () => props.series.findIndex((item) => item.key === series.key);
                  return (
                    <div class="chart-tip-row">
                      <i class="legend-swatch" style={`--swatch: ${series.color()}`} />
                      <span class="chart-tip-label">{series.label()}</span>
                      <b class="chart-tip-value">{series.format(state().values[i()] ?? 0)}</b>
                    </div>
                  );
                }}
              </For>
            </div>
          )}
        </Show>
      </div>
    </div>
  );
}

/** 图表加载骨架（Kumo loading state：柔和的面积/条带占位）。 */
export function ChartSkeleton(props: { height?: number; bars?: boolean }) {
  return (
    <div class="chart-skeleton" style={`height: ${(props.height ?? 220) + 36}px`} role="status" aria-label={t("common.loading")}>
      <div class="chart-skeleton-area" classList={{ bars: props.bars }} />
      <div class="chart-skeleton-axis" />
    </div>
  );
}

/** 实时流量图（上传/下载双线 + 柔和渐变面积 + 可交互图例）。 */
export function TrafficChart(props: { points: TrafficPoint[]; height?: number; windowSec?: number }) {
  const height = () => props.height ?? 240;
  const windowSec = () => props.windowSec ?? 120;
  const series: ChartSeries[] = [
    { key: "up", label: () => t("chart.up"), color: () => token("--chart-up", "#0b9e73"), format: rateLabel },
    { key: "down", label: () => t("chart.down"), color: () => token("--chart-down", "#2563eb"), format: rateLabel },
  ];

  const data = (): uPlot.AlignedData => {
    const now = Math.floor(Date.now() / 1000);
    const from = now - windowSec();
    const points = props.points.filter((point) => point.t >= from && point.t <= now + 1);
    const xs = [from, ...points.map((point) => point.t)];
    const up = [points[0]?.up ?? 0, ...points.map((point) => point.up)];
    const down = [points[0]?.down ?? 0, ...points.map((point) => point.down)];
    if (xs[xs.length - 1] < now) {
      xs.push(now);
      up.push(up[up.length - 1]);
      down.push(down[down.length - 1]);
    }
    return [xs, up, down] as uPlot.AlignedData;
  };

  const current = () => {
    const last = props.points[props.points.length - 1];
    return [last?.up ?? 0, last?.down ?? 0];
  };

  const yRange = (hidden: ReadonlySet<string>): [number, number] => {
    const rows = data();
    let max = 0;
    series.forEach((item, i) => {
      if (hidden.has(item.key)) return;
      for (const value of rows[i + 1] as number[]) if (value > max) max = value;
    });
    return [0, Math.max(1024, max * 1.25)];
  };

  return (
    <Show when={props.points.length > 1} fallback={<ChartSkeleton height={height()} />}>
      <TimeChart
        series={series}
        data={data()}
        xRange={() => {
          const xs = data()[0] as number[];
          return [xs[0], xs[xs.length - 1]];
        }}
        yRange={yRange}
        ySplits={rateSplits}
        yFormat={rateLabel}
        currentValues={current}
        height={height()}
        ariaLabel={t("overview.chart.flow")}
      />
    </Show>
  );
}

/** 内存曲线（0 → limit；Kumo threshold 参考线）。 */
export function MemoryChart(props: { points: MemoryPoint[]; height?: number; limit: number }) {
  const height = () => props.height ?? 180;
  const series: ChartSeries[] = [
    { key: "memory", label: () => t("chart.memory"), color: () => token("--chart-memory", "#7c3aed"), format: byteLabel },
  ];

  const data = (): uPlot.AlignedData => {
    const now = Math.floor(Date.now() / 1000);
    const from = now - 300;
    const points = props.points.filter((point) => point.t >= from && point.t <= now + 1);
    const xs = [from, ...points.map((point) => point.t)];
    const inuse = [points[0]?.inuse ?? 0, ...points.map((point) => point.inuse)];
    if (xs[xs.length - 1] < now) {
      xs.push(now);
      inuse.push(inuse[inuse.length - 1]);
    }
    return [xs, inuse] as uPlot.AlignedData;
  };

  const current = () => [props.points[props.points.length - 1]?.inuse ?? 0];

  const yRange = (): [number, number] => {
    const rows = data();
    let max = 0;
    for (const value of rows[1] as number[]) if (value > max) max = value;
    const limit = props.limit;
    const top = limit > 0 ? Math.max(limit * 1.2, max * 1.15) : Math.max(max * 1.3, 64 * 1024 * 1024);
    return [0, top];
  };

  return (
    <Show when={props.points.length > 1} fallback={<ChartSkeleton height={height()} />}>
      <TimeChart
        series={series}
        data={data()}
        xRange={() => {
          const xs = data()[0] as number[];
          return [xs[0], xs[xs.length - 1]];
        }}
        yRange={yRange}
        ySplits={byteSplits}
        yFormat={byteLabel}
        currentValues={current}
        height={height()}
        toggleable={false}
        threshold={props.limit}
        thresholdLabel={props.limit > 0 ? t("chart.limit", { limit: byteLabel(props.limit) }) : undefined}
        ariaLabel={t("overview.chart.memory")}
      />
    </Show>
  );
}

/** 连接数趋势（Kumo bar 风格：圆角柱 + 整数轴 + 十字线/tooltip）。 */
export function ConnectionsChart(props: { points: ConnPeak[]; height?: number }) {
  const height = () => props.height ?? 150;
  const series: ChartSeries[] = [
    { key: "connections", label: () => t("chart.connections"), color: () => token("--chart-conn", "#e4660f"), format: (value) => String(Math.round(value)) },
  ];
  const sample = () => props.points.slice(-40);

  const data = (): uPlot.AlignedData => {
    const rows = sample();
    return [rows.map((point) => point.t), rows.map((point) => point.n)] as uPlot.AlignedData;
  };

  const current = () => [sample()[sample().length - 1]?.n ?? 0];

  const yRange = (): [number, number] => {
    let max = 0;
    for (const point of sample()) if (point.n > max) max = point.n;
    return [0, Math.max(4, Math.ceil(max * 1.25))];
  };

  return (
    <Show when={props.points.length > 1} fallback={<ChartSkeleton height={height()} bars />}>
      <TimeChart
        series={series}
        data={data()}
        xRange={() => {
          const xs = data()[0] as number[];
          const pad = xs.length > 1 ? Math.max(0.5, (xs[xs.length - 1] - xs[0]) / (xs.length - 1) / 2) : 0.5;
          return [xs[0] - pad, xs[xs.length - 1] + pad];
        }}
        yRange={yRange}
        ySplits={countSplits}
        yFormat={(value) => String(Math.round(value))}
        currentValues={current}
        height={height()}
        bar
        toggleable={false}
        ariaLabel={t("overview.chart.connTrend")}
      />
    </Show>
  );
}
