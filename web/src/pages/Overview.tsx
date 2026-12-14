import { For, Show } from "solid-js";
import Card from "../components/Card";
import UPlotChart from "../components/UPlotChart";
import { fmtRate, fmtTotal } from "../format";
import { t } from "../i18n";
import type { Meta, Overview as OverviewData, TagStat, TrafficPoint } from "../api";

// 总览页：身份/速率/累计/连接/内存 + 实时流量图（P5：i18n + 可访问性）。
export default function OverviewPage(props: {
  meta: Meta | null;
  overview: OverviewData | null;
  points: TrafficPoint[];
  tags?: TagStat[];
}) {
  const ov = () => props.overview;
  // 静态预览（截图/文档）：offline 模式不挂载 uPlot，避免无头浏览器在图表生命周期上挂起。
  const offlinePreview =
    typeof window !== "undefined" && new URLSearchParams(window.location.search).has("offline");
  return (
    <div class="page">
      <div class="cards">
        <Card title={t("overview.upRate")} value={fmtRate(ov()?.up ?? 0)} />
        <Card title={t("overview.downRate")} value={fmtRate(ov()?.down ?? 0)} />
        <Card title={t("overview.upTotal")} value={fmtTotal(ov()?.up_total ?? 0)} />
        <Card title={t("overview.downTotal")} value={fmtTotal(ov()?.down_total ?? 0)} />
        <Card title={t("overview.connections")} value={ov()?.connections ?? 0} />
        <Card
          title={t("overview.memory")}
          value={fmtTotal(ov()?.memory_inuse ?? 0)}
          hint={
            ov()?.memory_limit
              ? t("overview.memoryLimit", { limit: fmtTotal(ov()?.memory_limit ?? 0) })
              : undefined
          }
        />
      </div>
      <section class="panel" aria-labelledby="overview-realtime">
        <div class="panel-head">
          <h2 id="overview-realtime">{t("overview.realtime")}</h2>
          <span class="muted">{t("overview.realtimeHint")}</span>
        </div>
        <Show when={!offlinePreview} fallback={<p class="muted">{t("overview.realtimeHint")}</p>}>
          <UPlotChart data={props.points} height={260} />
        </Show>
      </section>
      <Show when={props.meta?.kind === "xray" && (props.tags?.length ?? 0) === 0}>
        <div class="notice" role="note">
          {t("overview.tagsEmpty")}
        </div>
      </Show>
      <Show when={props.meta?.kind === "xray" && (props.tags?.length ?? 0) > 0}>
        <section class="panel" aria-labelledby="overview-tags">
          <div class="panel-head">
            <h2 id="overview-tags">{t("overview.tags")}</h2>
            <span class="muted">{t("overview.tagsHint")}</span>
          </div>
          <table class="table tags-table">
            <thead>
              <tr>
                <th scope="col">{t("overview.tagsKind")}</th>
                <th scope="col">{t("overview.tagsTag")}</th>
                <th scope="col">{t("overview.tagsUp")}</th>
                <th scope="col">{t("overview.tagsDown")}</th>
              </tr>
            </thead>
            <tbody>
              <For each={props.tags}>
                {(tag) => (
                  <tr>
                    <td>{tag.kind}</td>
                    <td>{tag.tag}</td>
                    <td>{fmtTotal(tag.up)}</td>
                    <td>{fmtTotal(tag.down)}</td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </section>
      </Show>
      <section class="panel" aria-labelledby="overview-kernel">
        <div class="panel-head">
          <h2 id="overview-kernel">{t("overview.kernelInfo")}</h2>
        </div>
        <div class="kv">
          <span>{t("overview.kernel")}</span>
          <b>{props.meta?.kind ?? "-"}</b>
          <span>{t("overview.version")}</span>
          <b>{props.meta?.version ?? "-"}</b>
          <span>{t("overview.mode")}</span>
          <b>{ov()?.mode ?? "-"}</b>
        </div>
      </section>
    </div>
  );
}
