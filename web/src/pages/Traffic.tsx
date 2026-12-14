import Card from "../components/Card";
import UPlotChart from "../components/UPlotChart";
import { fmtRate } from "../format";
import type { TrafficPoint } from "../api";

// 流量页：实时速率曲线（SSE 1Hz，保留 120 点 ≈ 2 分钟）。
export default function TrafficPage(props: { points: TrafficPoint[] }) {
  const last = () => props.points[props.points.length - 1];
  const peak = () => {
    let up = 0;
    let down = 0;
    for (const p of props.points) {
      if (p.up > up) up = p.up;
      if (p.down > down) down = p.down;
    }
    return { up, down };
  };
  return (
    <div class="page">
      <div class="cards">
        <Card title="当前上传" value={fmtRate(last()?.up ?? 0)} />
        <Card title="当前下载" value={fmtRate(last()?.down ?? 0)} />
        <Card title="峰值上传" value={fmtRate(peak().up)} hint="最近 2 分钟" />
        <Card title="采样点" value={props.points.length} hint="最多 120 个" />
      </div>
      <section class="panel">
        <div class="panel-head">
          <h2>速率曲线</h2>
          <span class="muted">上传 / 下载（B/s）</span>
        </div>
        <UPlotChart data={props.points} height={340} />
      </section>
    </div>
  );
}
