import { createEffect, onCleanup, onMount } from "solid-js";
import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";
import type { MemoryPoint, TrafficPoint } from "../api";
import { t } from "../i18n";

/** 从 CSS 变量解析颜色（canvas 不认 var()）。 */
function cssVar(name: string, fallback: string): string {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return value || fallback;
}

/** 生成"漂亮"的刻度：步长取 1/2/5×10^n，约 count 段。 */
function niceSplits(min: number, max: number, count: number): number[] {
  const span = Math.max(max - min, 1);
  const raw = span / count;
  const magnitude = Math.pow(10, Math.floor(Math.log10(raw)));
  const normalized = raw / magnitude;
  const step = (normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10) * magnitude;
  const start = Math.ceil(min / step) * step;
  const out: number[] = [];
  for (let value = start; value <= max + step * 1e-6; value += step) out.push(value);
  return out;
}

function rateLabel(value: number): string {
  if (value >= 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB/s`;
  if (value >= 1024) {
    const kb = value / 1024;
    return `${kb >= 10 ? Math.round(kb) : kb.toFixed(1)} KB/s`;
  }
  return `${Math.round(value)} B/s`;
}

function byteLabel(value: number): string {
  if (value >= 1024 * 1024 * 1024) return `${(value / (1024 * 1024 * 1024)).toFixed(1)} GB`;
  if (value >= 1024 * 1024) return `${Math.round(value / (1024 * 1024))} MB`;
  if (value >= 1024) return `${Math.round(value / 1024)} KB`;
  return `${Math.round(value)} B`;
}

/** 速率轴：按 KB 取整步长，避免 2.0/3.9 KB/s 这类怪刻度。 */
function rateSplits(min: number, max: number): number[] {
  return niceSplits(min / 1024, max / 1024, 5).map((value) => value * 1024);
}

/** 字节轴：按 MiB 取整步长。 */
function byteSplits(min: number, max: number): number[] {
  const mib = max / (1024 * 1024);
  if (mib >= 1) return niceSplits(min / (1024 * 1024), mib, 5).map((value) => value * 1024 * 1024);
  return niceSplits(min, max, 4);
}

function axisColors(): { axis: string; grid: string } {
  return {
    axis: cssVar("--chart-axis", "rgba(148,163,184,0.55)"),
    grid: cssVar("--chart-grid", "rgba(148,163,184,0.14)"),
  };
}

function timeSplits(_u: uPlot, _axisIdx: number, min: number, max: number): number[] {
  const span = Math.max(max - min, 1);
  const steps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600];
  const step = steps.find((value) => value >= span / 6) ?? Math.ceil(span / 6);
  const start = Math.ceil(min / step) * step;
  const out: number[] = [];
  for (let value = start; value <= max; value += step) out.push(value);
  return out;
}

function timeValues(_u: uPlot, splits: number[]): string[] {
  let previous = "";
  return splits.map((split) => {
    const seconds = Math.round(split);
    const text = new Date(seconds * 1000).toLocaleTimeString("zh-CN", {
      hour12: false,
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
    if (text === previous) return "";
    previous = text;
    return text;
  });
}

function baseOptions(width: number, height: number, yValues: (values: number[]) => string[], ySize = 64): uPlot.Options {
  const colors = axisColors();
  return {
    width,
    height,
    series: [{}],
    legend: { show: false },
    cursor: { show: true, y: false, points: { size: 5 } },
    scales: { x: { time: true }, y: {} },
    axes: [
      {
        stroke: colors.axis,
        grid: { stroke: colors.grid, width: 1 },
        ticks: { stroke: colors.grid },
        font: "11px system-ui, sans-serif",
        size: 24,
        splits: timeSplits,
        values: timeValues,
      },
      {
        stroke: colors.axis,
        grid: { stroke: colors.grid, width: 1 },
        ticks: { stroke: colors.grid },
        font: "11px system-ui, sans-serif",
        size: ySize,
        splits: (_u, _axis, min, max) => niceSplits(min, max, 5),
        values: (_u, splits) => splits.map((value) => yValues([value])[0]),
      },
    ],
  };
}

/** 实时流量图（上行/下行双线面积）。 */
export function TrafficChart(props: { points: TrafficPoint[]; height?: number; windowSec?: number }) {
  let host!: HTMLDivElement;
  let chart: uPlot | undefined;
  const height = () => props.height ?? 240;
  const windowSec = () => props.windowSec ?? 120;

  const buildData = (): { data: uPlot.AlignedData; max: number } => {
    const now = Math.floor(Date.now() / 1000);
    const from = now - windowSec();
    const points = props.points.filter((point) => point.t >= from && point.t <= now + 1);
    // 始终把 x 轴铺满 [from, now] 窗口，避免数据点稀疏时刻度按数据范围计算而变成 1s 一格。
    const xs = [from, ...points.map((point) => point.t)];
    const upSeries = [points[0]?.up ?? 0, ...points.map((point) => point.up)];
    const downSeries = [points[0]?.down ?? 0, ...points.map((point) => point.down)];
    if (xs[xs.length - 1] < now) {
      xs.push(now);
      upSeries.push(upSeries[upSeries.length - 1]);
      downSeries.push(downSeries[downSeries.length - 1]);
    }
    return {
      data: [xs, upSeries, downSeries],
      max: Math.max(...points.map((point) => Math.max(point.up, point.down)), 0),
    };
  };

  const applyRange = () => {
    const { max } = buildData();
    if (!chart) return;
    (chart.scales!.y as uPlot.Scale).range = (_u, _dataMin, _dataMax) => [0, Math.max(1024, max * 1.25)];
  };

  const create = () => {
    const colors = axisColors();
    const width = host.clientWidth || 600;
    const options = baseOptions(width, height(), (values) => values.map(rateLabel));
    options.axes![1].splits = (_u, _axis, min, max) => rateSplits(min, max);
    options.scales!.x.range = () => {
      const now = Date.now() / 1000;
      return [now - windowSec(), now];
    };
    const current = buildData();
    (options.scales!.y as uPlot.Scale).range = () => [0, Math.max(1024, current.max * 1.25)];
    const upColor = cssVar("--up", "#2dd4a7");
    const downColor = cssVar("--down", "#4f9cf7");
    chart = new uPlot(
      {
        ...options,
        series: [
          {},
          { label: t("chart.up"), stroke: upColor, width: 1.6, fill: "rgba(45,212,167,0.10)", points: { show: false } },
          { label: t("chart.down"), stroke: downColor, width: 1.6, fill: "rgba(79,156,247,0.10)", points: { show: false } },
        ],
      },
      current.data,
      host,
    );
    void colors;
  };

  onMount(() => {
    create();
    const observer = new ResizeObserver(() => {
      if (chart && host.clientWidth > 0) chart.setSize({ width: host.clientWidth, height: height() });
    });
    observer.observe(host);
    onCleanup(() => {
      observer.disconnect();
      chart?.destroy();
      chart = undefined;
    });
  });

  createEffect(() => {
    if (!chart) return;
    applyRange();
    chart.setData(buildData().data);
  });

  const last = () => props.points[props.points.length - 1];

  return (
    <div class="chart-host">
      <div ref={host} />
      <div class="chart-legend">
        <span class="legend-item">
          <i class="legend-swatch" style="--swatch: var(--up)" />
          {t("traffic.legendUp")}
          <span class="legend-value">{rateLabel(last()?.up ?? 0)}</span>
        </span>
        <span class="legend-item">
          <i class="legend-swatch" style="--swatch: var(--down)" />
          {t("traffic.legendDown")}
          <span class="legend-value">{rateLabel(last()?.down ?? 0)}</span>
        </span>
      </div>
    </div>
  );
}

/** 内存曲线（0 → limit）。 */
export function MemoryChart(props: { points: MemoryPoint[]; height?: number; limit: number }) {
  let host!: HTMLDivElement;
  let chart: uPlot | undefined;
  const height = () => props.height ?? 180;

  const buildData = (): { data: uPlot.AlignedData; max: number } => {
    const now = Math.floor(Date.now() / 1000);
    const points = props.points.filter((point) => point.t >= now - 300);
    const max = Math.max(...props.points.map((point) => point.inuse), 0);
    const from = now - 300;
    const xs = [from, ...points.map((point) => point.t)];
    const series = [points[0]?.inuse ?? 0, ...points.map((point) => point.inuse)];
    if (xs[xs.length - 1] < now) {
      xs.push(now);
      series.push(series[series.length - 1]);
    }
    return { data: [xs, series], max };
  };

  const rangeMax = () => (props.limit > 0 ? props.limit : Math.max(buildData().max * 1.3, 64 * 1024 * 1024));

  const create = () => {
    const width = host.clientWidth || 400;
    const options = baseOptions(width, height(), (values) => values.map(byteLabel));
    options.axes![1].splits = (_u, _axis, min, max) => byteSplits(min, max);
    options.scales!.x.range = () => {
      const now = Date.now() / 1000;
      return [now - 300, now];
    };
    (options.scales!.y as uPlot.Scale).range = () => [0, rangeMax()];
    const memoryColor = cssVar("--memory", "#a78bfa");
    chart = new uPlot(
      {
        ...options,
        series: [{}, { label: t("chart.memory"), stroke: memoryColor, width: 1.6, fill: "rgba(167,139,250,0.12)", points: { show: false } }],
      },
      buildData().data,
      host,
    );
    const observer = new ResizeObserver(() => {
      if (chart && host.clientWidth > 0) chart.setSize({ width: host.clientWidth, height: height() });
    });
    observer.observe(host);
    onCleanup(() => {
      observer.disconnect();
      chart?.destroy();
      chart = undefined;
    });
  };

  onMount(create);

  createEffect(() => {
    if (!chart) return;
    (chart.scales!.y as uPlot.Scale).range = () => [0, rangeMax()];
    chart.setData(buildData().data);
  });

  return <div ref={host} />;
}
