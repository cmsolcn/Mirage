import { StatCard, Widget } from "../components/ui";
import { TrafficChart } from "../components/charts";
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
  const series = (key: "up" | "down") => props.points.slice(-60).map((point) => point[key]);

  return (
    <div class="page">
      <div class="page-head">
        <div>
          <h2>{t("tab.traffic")}</h2>
          <p class="sub">{t("pages.trafficSub")}</p>
        </div>
      </div>
      <div class="stat-grid stat-grid-4">
        <StatCard
          label={t("traffic.currentUp")}
          value={fmtRate(last()?.up ?? 0)}
          icon="up"
          tone="var(--up)"
          spark={series("up")}
          sparkTone="up"
        />
        <StatCard
          label={t("traffic.currentDown")}
          value={fmtRate(last()?.down ?? 0)}
          icon="down"
          tone="var(--down)"
          spark={series("down")}
          sparkTone="down"
        />
        <StatCard
          label={t("traffic.peakUp")}
          value={fmtRate(peak().up)}
          icon="gauge"
          tone="var(--warn)"
          sub={t("traffic.peakHint")}
        />
        <StatCard label={t("traffic.samples")} value={props.points.length} icon="clock" sub={t("traffic.samplesHint")} />
      </div>
      <div class="widget-grid">
        <Widget title={t("traffic.curve")} hint={t("traffic.curveHint")} span={12}>
          <TrafficChart points={props.points} height={360} />
        </Widget>
      </div>
    </div>
  );
}
