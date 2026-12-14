import uPlot from "uplot";
import "uplot/dist/uPlot.min.css";
import { createEffect, onCleanup, onMount } from "solid-js";
import { fmtRate } from "../format";
import type { TrafficPoint } from "../api";

// 流量时序图：SSE 环形缓冲（最多 120 点），uPlot Canvas 渲染。
export default function UPlotChart(props: { data: TrafficPoint[]; height?: number }) {
  let el!: HTMLDivElement;
  let chart: uPlot | undefined;

  const height = () => props.height ?? 220;

  const aligned = (): uPlot.AlignedData => {
    const pts = props.data;
    if (pts.length === 0) {
      const now = Math.floor(Date.now() / 1000);
      return [
        [now - 60, now],
        [0, 0],
        [0, 0],
      ];
    }
    return [pts.map((p) => p.t), pts.map((p) => p.up), pts.map((p) => p.down)];
  };

  const build = () => {
    if (!el || el.clientWidth === 0) return;
    chart?.destroy();
    chart = new uPlot(
      {
        width: el.clientWidth,
        height: height(),
        padding: [12, 8, 8, 8],
        series: [
          {},
          { label: "上传", stroke: "#34d399", width: 2, value: (_u, v) => (v == null ? "-" : fmtRate(v)) },
          { label: "下载", stroke: "#60a5fa", width: 2, value: (_u, v) => (v == null ? "-" : fmtRate(v)) },
        ],
        scales: {
          // 固定 2 分钟窗口：避免数据点很少时自动缩放出现重复的秒级刻度标签。
          x: { time: true, range: () => [Date.now() / 1000 - 120, Date.now() / 1000] },
          y: { range: (_u, _min, max) => [0, Math.max(max, 1024)] },
        },
        axes: [
          {
            stroke: "#8b9bb4",
            grid: { stroke: "#223046" },
            ticks: { stroke: "#223046" },
            values: (_u, vals) =>
              vals.map((v) => new Date(v * 1000).toLocaleTimeString("zh-CN", { hour12: false })),
          },
          {
            stroke: "#8b9bb4",
            grid: { stroke: "#223046" },
            ticks: { stroke: "#223046" },
            size: 70,
            values: (_u, vals) => vals.map((v) => fmtRate(v)),
          },
        ],
        legend: { show: true },
        cursor: { drag: { x: true, y: false } },
      },
      aligned(),
    );
    el.appendChild(chart.root);
  };

  onMount(() => {
    build();
    const ro = new ResizeObserver(() => {
      if (chart && el.clientWidth > 0) chart.setSize({ width: el.clientWidth, height: height() });
    });
    ro.observe(el);
    onCleanup(() => {
      ro.disconnect();
      chart?.destroy();
      chart = undefined;
    });
  });

  createEffect(() => {
    // 依赖 props.data：每次 SSE 样本都重绘。
    aligned();
    if (chart) chart.setData(aligned());
  });

  return <div class="chart" ref={el} />;
}
