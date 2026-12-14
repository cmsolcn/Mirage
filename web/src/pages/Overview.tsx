import Card from "../components/Card";
import UPlotChart from "../components/UPlotChart";
import { fmtRate, fmtTotal } from "../format";
import type { Meta, Overview as OverviewData, TrafficPoint } from "../api";

// 总览页：身份/速率/累计/连接/内存 + 实时流量图。
export default function OverviewPage(props: {
  meta: Meta | null;
  overview: OverviewData | null;
  points: TrafficPoint[];
}) {
  const ov = () => props.overview;
  return (
    <div class="page">
      <div class="cards">
        <Card title="上传速率" value={fmtRate(ov()?.up ?? 0)} />
        <Card title="下载速率" value={fmtRate(ov()?.down ?? 0)} />
        <Card title="上传总量" value={fmtTotal(ov()?.up_total ?? 0)} />
        <Card title="下载总量" value={fmtTotal(ov()?.down_total ?? 0)} />
        <Card title="活动连接" value={ov()?.connections ?? 0} />
        <Card
          title="内存占用"
          value={fmtTotal(ov()?.memory_inuse ?? 0)}
          hint={ov()?.memory_limit ? `上限 ${fmtTotal(ov()?.memory_limit ?? 0)}` : undefined}
        />
      </div>
      <section class="panel">
        <div class="panel-head">
          <h2>实时流量</h2>
          <span class="muted">最近 2 分钟（SSE 1Hz）</span>
        </div>
        <UPlotChart data={props.points} height={260} />
      </section>
      <section class="panel">
        <div class="panel-head">
          <h2>内核信息</h2>
        </div>
        <div class="kv">
          <span>内核</span>
          <b>{props.meta?.kind ?? "-"}</b>
          <span>版本</span>
          <b>{props.meta?.version ?? "-"}</b>
          <span>模式</span>
          <b>{ov()?.mode ?? "-"}</b>
        </div>
      </section>
    </div>
  );
}
