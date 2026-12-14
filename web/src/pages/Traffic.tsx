import Card from "../components/Card";
import UPlotChart from "../components/UPlotChart";
import { fmtRate } from "../format";
import { t } from "../i18n";
import type { TrafficPoint } from "../api";

// 流量页：实时速率曲线（SSE 1Hz，保留 120 点 ≈ 2 分钟）。
export default function TrafficPage(props: { points: TrafficPoint[] }) {
  const last = () => props.points[props.points.length - 1];
  const peak = () => {
    let up = 0;
    let down = 0;
    for (const point of props.points) {
      if (point.up > up) up = point.up;
      if (point.down > down) down = point.down;
    }
    return { up, down };
  };
  return (
    <div class="page">
      <div class="cards">
        <Card title={t("traffic.currentUp")} value={fmtRate(last()?.up ?? 0)} />
        <Card title={t("traffic.currentDown")} value={fmtRate(last()?.down ?? 0)} />
        <Card title={t("traffic.peakUp")} value={fmtRate(peak().up)} hint={t("traffic.peakHint")} />
        <Card title={t("traffic.samples")} value={props.points.length} hint={t("traffic.samplesHint")} />
      </div>
      <section class="panel" aria-labelledby="traffic-curve">
        <div class="panel-head">
          <h2 id="traffic-curve">{t("traffic.curve")}</h2>
          <span class="muted">{t("traffic.curveHint")}</span>
        </div>
        <UPlotChart data={props.points} height={340} />
      </section>
    </div>
  );
}
