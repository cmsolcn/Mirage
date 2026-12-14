import { createMemo, createSignal, Show } from "solid-js";
import { api } from "../api";
import { t } from "../i18n";
import { fmtAge, fmtClock, ruleZh } from "../format";
import { virtualRange } from "../virtual";
import { Button, Dialog, EmptyState, Input, Select, toast } from "../components/ui";
import type { Connection } from "../api";

const ROW_HEIGHT = 40;
const VIEWPORT = 520;

function dest(c: Connection): string {
  const ip = c.destination_ip ?? "";
  const port = c.destination_port ?? "";
  return port ? `${ip}:${port}` : ip || "-";
}

function source(c: Connection): string {
  const ip = c.source_ip ?? "";
  const port = c.source_port ?? "";
  return port ? `${ip}:${port}` : ip || "-";
}

// 连接页：搜索 + 虚拟表格 + 关闭单条/全部（P2 交互）。
export default function ConnectionsPage(props: { connections: Connection[] }) {
  const [detail, setDetail] = createSignal<Connection | null>(null);
  const [search, setSearch] = createSignal("");
  const [scrollTop, setScrollTop] = createSignal(0);
  const [hidden, setHidden] = createSignal<Set<string>>(new Set());
  const [hideAll, setHideAll] = createSignal(false);
  const [error, setError] = createSignal("");
  const [confirming, setConfirming] = createSignal(false);
  const [sortMode, setSortMode] = createSignal("default");

  const visible = createMemo(() => {
    if (hideAll()) return [];
    const closed = hidden();
    return props.connections.filter((c) => !closed.has(c.id));
  });
  const filtered = createMemo(() => {
    const q = search().trim().toLowerCase();
    const list = q
      ? visible().filter((c) =>
          [
            c.host,
            c.rule,
            c.rule_payload,
            c.source_ip,
            c.destination_ip,
            c.process,
            (c.chains ?? []).join(" "),
          ]
            .join(" ")
            .toLowerCase()
            .includes(q),
        )
      : visible().slice();
    if (sortMode() === "traffic") {
      list.sort((a, b) => b.upload + b.download - (a.upload + a.download));
    } else if (sortMode() === "duration") {
      list.sort((a, b) => Date.parse(a.start) - Date.parse(b.start));
    }
    return list;
  });
  const totals = createMemo(() =>
    filtered().reduce((acc, c) => ({ up: acc.up + c.upload, down: acc.down + c.download }), { up: 0, down: 0 }),
  );
  const range = createMemo(() => virtualRange(filtered().length, scrollTop(), VIEWPORT, ROW_HEIGHT));
  const rows = createMemo(() => filtered().slice(range().start, range().end));

  const closeOne = async (id: string) => {
    setError("");
    try {
      await api.closeConnection(id);
      const next = new Set(hidden());
      next.add(id);
      setHidden(next);
      toast(t("connections.closedOne"), "ok");
    } catch (e: unknown) {
      setError(String(e));
    }
  };

  const closeFiltered = async () => {
    setError("");
    const ids = filtered().map((c) => c.id);
    let closed = 0;
    for (const id of ids) {
      try {
        await api.closeConnection(id);
        const next = new Set(hidden());
        next.add(id);
        setHidden(next);
        closed += 1;
      } catch (e: unknown) {
        setError(String(e));
        break;
      }
    }
    toast(t("connections.closedFiltered", { n: closed }), "ok");
  };

  const closeAll = async () => {
    setError("");
    try {
      await api.closeAllConnections();
      setHideAll(true);
      setConfirming(false);
      toast(t("connections.closedAll"), "ok");
    } catch (e: unknown) {
      setError(String(e));
      toast(String(e), "danger");
    }
  };

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <section class="panel">
        <div class="panel-head">
          <h2>{t("connections.title")}</h2>
          <div class="toolbar-inline">
            <span class="muted">{t("connections.count", { n: filtered().length })}</span>
            <span class="muted">
              {t("connections.totalTraffic", { up: fmtTotalShort(totals().up), down: fmtTotalShort(totals().down) })}
            </span>
            <Select
              value={sortMode()}
              size="sm"
              ariaLabel={t("connections.sort")}
              onChange={setSortMode}
              options={[
                { value: "default", label: t("connections.sortDefault") },
                { value: "traffic", label: t("connections.sortTraffic") },
                { value: "duration", label: t("connections.sortDuration") },
              ]}
            />
            <Show when={search().trim()}>
              <Button variant="ghost" size="xs" onClick={() => void closeFiltered()}>
                {t("connections.closeFiltered")}
              </Button>
            </Show>
            <Button variant="danger" size="xs" onClick={() => setConfirming(true)}>
              {t("connections.closeAll")}
            </Button>
          </div>
        </div>
        <div class="toolbar">
          <Input
            value={search()}
            placeholder={t("connections.search")}
            ariaLabel={t("connections.search")}
            onInput={(value) => {
              setSearch(value);
              setScrollTop(0);
            }}
          />
        </div>
        <Show when={filtered().length === 0}>
          <EmptyState icon="filter" title={t("connections.empty")} hint={t("connections.emptyHint")} />
        </Show>
        <Show when={filtered().length > 0}>
        <div class="vt-head">
            <span>{t("connections.thTime")}</span>
            <span>{t("connections.thHost")}</span>
            <span>{t("connections.thRule")}</span>
            <span>{t("connections.thChains")}</span>
            <span>{t("connections.thDest")}</span>
            <span class="num">{t("connections.thTraffic")}</span>
            <span>{t("connections.thActions")}</span>
          </div>
          <div
            class="vt-scroll"
            style={`height: ${VIEWPORT}px`}
            onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
          >
            <div style={`height: ${range().totalHeight}px; position: relative`}>
              <div style={`transform: translateY(${range().offsetY}px)`}>
                {rows().map((c) => (
                  <div class="vt-row" style={`height: ${ROW_HEIGHT}px`} title={`${c.id} ${c.type ?? ""}`} onClick={() => setDetail(c)}>
                    <span class="muted">{fmtClock(c.start)}</span>
                    <span class="ellipsis">{c.host || c.sniff_host || "-"}</span>
                    <span class="ellipsis">
                      {ruleZh(c.rule ?? "", c.rule_payload)}
                      <span class="muted"> · {fmtAge(c.start)}</span>
                    </span>
                    <span class="ellipsis">{(c.chains ?? []).join(" → ") || "-"}</span>
                    <span class="ellipsis muted">
                      {source(c)} → {dest(c)}
                    </span>
                    <span class="num">
                      {fmtTotalShort(c.upload)} / {fmtTotalShort(c.download)}
                    </span>
                    <span class="row-actions">
                      <Button variant="ghost" size="xs" onClick={() => setDetail(c)}>
                        {t("connections.detail")}
                      </Button>
                      <Button variant="ghost" size="xs" onClick={() => void closeOne(c.id)}>
                        {t("connections.close")}
                      </Button>
                    </span>
                  </div>
                ))}
              </div>
            </div>
          </div>        </Show>
      </section>
      <Dialog
        open={confirming()}
        title={t("connections.dialogCloseAll")}
        confirmLabel={t("connections.closeAll")}
        cancelLabel={t("dialog.cancel")}
        danger
        onCancel={() => setConfirming(false)}
        onConfirm={closeAll}
      >
        <p>{t("connections.confirmCloseAll")}</p>
      </Dialog>

      <Dialog
        open={detail() !== null}
        title={t("connections.detailTitle")}
        confirmLabel={t("dialog.close")}
        cancelLabel={t("dialog.cancel")}
        onCancel={() => setDetail(null)}
        onConfirm={() => setDetail(null)}
      >
        <Show when={detail()}>
          {(c) => (
            <dl class="detail-grid">
              <dt>{t("connections.detailId")}</dt>
              <dd class="mono">{c().id}</dd>
              <dt>{t("connections.detailStart")}</dt>
              <dd>{fmtClock(c().start)}</dd>
              <dt>{t("connections.detailHost")}</dt>
              <dd>{c().host || c().sniff_host || "-"}</dd>
              <dt>{t("connections.detailType")}</dt>
              <dd>{[c().type, c().network].filter(Boolean).join(" / ") || "-"}</dd>
              <dt>{t("connections.detailSource")}</dt>
              <dd class="mono">{source(c())}</dd>
              <dt>{t("connections.detailDest")}</dt>
              <dd class="mono">{dest(c())}</dd>
              <dt>{t("connections.detailChains")}</dt>
              <dd>{(c().chains ?? []).join(" → ") || "-"}</dd>
              <dt>{t("connections.detailRule")}</dt>
              <dd>{ruleZh(c().rule ?? "", c().rule_payload)}</dd>
              <dt>{t("connections.detailProcess")}</dt>
              <dd>{c().process || "-"}</dd>
              <dt>{t("connections.detailTraffic")}</dt>
              <dd>{fmtTotalShort(c().upload)} / {fmtTotalShort(c().download)}</dd>
              <dt>{t("connections.detailSpeed")}</dt>
              <dd>{fmtTotalShort(c().upload_speed)}/s / {fmtTotalShort(c().download_speed)}/s</dd>
            </dl>
          )}
        </Show>
      </Dialog>
    </div>
  );
}

// fmtTotalShort 连接表内的紧凑流量格式。
function fmtTotalShort(n: number): string {
  if (!n) return "0";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 ** 3) return `${(n / 1024 ** 2).toFixed(1)} MB`;
  return `${(n / 1024 ** 3).toFixed(2)} GB`;
}
