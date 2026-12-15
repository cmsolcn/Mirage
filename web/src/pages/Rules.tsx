import { createMemo, createSignal, For, onMount, Show } from "solid-js";
import { api, type Rule, type RuleProvider } from "../api";
import { t } from "../i18n";
import { fmtTime, ruleZh } from "../format";
import { virtualRange } from "../virtual";
import { Badge, Button, DetailList, Dialog, EmptyState, Input, Select, SkeletonRows, StatCard, Switch, toast } from "../components/ui";
import { persistedChoice } from "../persist";

const ROW_HEIGHT = 44;
const VIEWPORT = 480;

type RuleFilter = "all" | "enabled" | "disabled";
type RuleSort = "index" | "hits";

// 规则页：KPI、筛选/排序、虚拟化规则表、批量启停、详情/复制 payload 与规则 Provider 更新。
export default function RulesPage() {
  const [rules, setRules] = createSignal<Rule[]>([]);
  const [providers, setProviders] = createSignal<RuleProvider[]>([]);
  const [busy, setBusy] = createSignal<number | null>(null);
  const [batchBusy, setBatchBusy] = createSignal(false);
  const [providerBusy, setProviderBusy] = createSignal("");
  const [query, setQuery] = createSignal("");
  const [typeFilter, setTypeFilter] = createSignal("all");
  const [filter, setFilter] = persistedChoice<RuleFilter>("mirage.rules.filter", "all", ["all", "enabled", "disabled"] as const);
  const [sortMode, setSortMode] = persistedChoice<RuleSort>("mirage.rules.sort", "index", ["index", "hits"] as const);
  const [selected, setSelected] = createSignal<Set<number>>(new Set());
  const [scrollTop, setScrollTop] = createSignal(0);
  const [detail, setDetail] = createSignal<Rule | null>(null);
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(true);

  const load = async () => {
    setLoading(true);
    try {
      setRules(await api.rules());
      setError("");
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };
  const loadProviders = async () => {
    try {
      setProviders(await api.ruleProviders());
    } catch {
      /* Provider 不可用不影响规则表 */
    }
  };
  onMount(() => {
    void load();
    void loadProviders();
  });

  const types = createMemo(() => [...new Set(rules().map((rule) => rule.type).filter(Boolean))].sort());
  const maxHits = createMemo(() => rules().reduce((max, rule) => Math.max(max, rule.hit_count), 0) || 1);
  const totalHits = createMemo(() => rules().reduce((sum, rule) => sum + rule.hit_count, 0));
  const enabledCount = createMemo(() => rules().filter((rule) => !rule.disabled).length);

  const filtered = createMemo(() => {
    const q = query().trim().toLowerCase();
    const mode = filter();
    const type = typeFilter();
    const list = rules().filter((rule) => {
      if (mode === "enabled" && rule.disabled) return false;
      if (mode === "disabled" && !rule.disabled) return false;
      if (type !== "all" && rule.type !== type) return false;
      if (!q) return true;
      return `${rule.type} ${rule.payload} ${rule.proxy}`.toLowerCase().includes(q);
    });
    if (sortMode() === "hits") return list.slice().sort((a, b) => b.hit_count - a.hit_count || a.index - b.index);
    return list;
  });

  const listHeight = createMemo(() => Math.min(VIEWPORT, Math.max(ROW_HEIGHT + 2, filtered().length * ROW_HEIGHT + 2)));
  const range = createMemo(() => virtualRange(filtered().length, scrollTop(), listHeight(), ROW_HEIGHT));
  const rows = createMemo(() => filtered().slice(range().start, range().end));
  const selectedCount = () => selected().size;
  const allSelected = () => filtered().length > 0 && filtered().every((rule) => selected().has(rule.index));

  const toggleSelected = (index: number) => {
    const next = new Set(selected());
    if (next.has(index)) next.delete(index);
    else next.add(index);
    setSelected(next);
  };
  const toggleSelectAll = () => {
    if (allSelected()) {
      setSelected(new Set<number>());
      return;
    }
    setSelected(new Set(filtered().map((rule) => rule.index)));
  };

  const toggle = async (rule: Rule) => {
    setBusy(rule.index);
    try {
      await api.setRuleDisabled(rule.index, !rule.disabled);
      toast(!rule.disabled ? t("rules.disabled") : t("rules.enabled"), "ok");
      await load();
    } catch (err) {
      setError(String(err));
      toast(String(err), "danger");
    } finally {
      setBusy(null);
    }
  };

  const batchApply = async (disabled: boolean) => {
    if (selectedCount() === 0 || batchBusy()) return;
    setBatchBusy(true);
    const patch: Record<string, boolean> = {};
    for (const index of selected()) patch[String(index)] = disabled;
    try {
      await api.setRulesDisabled(patch);
      toast(t("rules.batchDone", { n: Object.keys(patch).length }), "ok");
      setSelected(new Set<number>());
      await load();
    } catch (err) {
      setError(String(err));
      toast(String(err), "danger");
    } finally {
      setBatchBusy(false);
    }
  };

  const copyPayload = async (rule: Rule) => {
    try {
      await navigator.clipboard.writeText(rule.payload);
      toast(t("common.copied"), "ok");
    } catch {
      window.prompt(t("rules.copyPayload"), rule.payload);
    }
  };

  const updateProvider = async (name: string) => {
    setProviderBusy(name);
    try {
      await api.updateRuleProvider(name);
      toast(t("rules.providerUpdated"), "ok");
      await loadProviders();
    } catch (err) {
      toast(String(err), "danger");
    } finally {
      setProviderBusy("");
    }
  };

  const filterOptions = [
    { value: "all", label: t("rules.filterAll") },
    { value: "enabled", label: t("rules.filterEnabled") },
    { value: "disabled", label: t("rules.filterDisabled") },
  ];
  const sortOptions = [
    { value: "index", label: t("rules.sortIndex") },
    { value: "hits", label: t("rules.sortHits") },
  ];
  const typeOptions = () => [{ value: "all", label: t("rules.typeAll") }, ...types().map((type) => ({ value: type, label: type }))];

  return (
    <div class="page rules-page">
      <div class="page-head">
        <div>
          <h2>{t("tab.rules")}</h2>
          <p class="sub">{t("pages.rulesSub")}</p>
        </div>
        <div class="actions">
          <Button variant="ghost" size="sm" icon="refresh" disabled={loading()} onClick={() => void load()}>
            {t("common.refresh")}
          </Button>
        </div>
      </div>
      <Show when={error()}>
        <div class="error-banner" role="alert">{error()}</div>
      </Show>
      <Show when={loading()}>
        <div class="panel"><SkeletonRows rows={6} /></div>
      </Show>
      <Show when={!loading()}>
        <div class="stat-grid stat-grid-4">
          <StatCard label={t("rules.kpiTotal")} value={rules().length} icon="rules" tone="var(--brand)" sub={t("rules.kpiTotalSub")} />
          <StatCard label={t("rules.kpiEnabled")} value={enabledCount()} icon="check" tone="var(--up)" sub={t("rules.kpiEnabledSub")} />
          <StatCard label={t("rules.kpiDisabled")} value={rules().length - enabledCount()} icon="pause" tone="var(--warn)" sub={t("rules.kpiDisabledSub")} />
          <StatCard label={t("rules.kpiHits")} value={totalHits()} icon="gauge" tone="var(--chart-cat-1)" sub={t("rules.kpiHitsSub")} />
        </div>

        <section class="panel" aria-labelledby="rules-title">
          <div class="panel-head">
            <div class="head-stack">
              <h2 id="rules-title">{t("rules.listTitle")}</h2>
              <span class="card-subline muted">
                {t("rules.count", { n: filtered().length })} · {t("rules.hits")}: {totalHits()}
              </span>
            </div>
            <div class="toolbar-inline">
              <Input
                id="page-search"
                size="sm"
                icon="search"
                value={query()}
                placeholder={t("rules.searchPlaceholder")}
                ariaLabel={t("rules.searchPlaceholder")}
                onInput={(value) => {
                  setQuery(value);
                  setScrollTop(0);
                }}
              />
              <Select value={filter()} options={filterOptions} size="sm" ariaLabel={t("rules.filterAll")} onChange={setFilter} />
              <Select value={typeFilter()} options={typeOptions()} size="sm" ariaLabel={t("rules.typeFilter")} onChange={setTypeFilter} />
              <Select value={sortMode()} options={sortOptions} size="sm" ariaLabel={t("rules.sort")} onChange={setSortMode} />
              <Button size="xs" variant="ghost" icon="check" onClick={toggleSelectAll} disabled={filtered().length === 0}>
                {allSelected() ? t("rules.clearSelection") : t("rules.selectAll")}
              </Button>
              <Button size="xs" icon="play" disabled={batchBusy() || selectedCount() === 0} onClick={() => void batchApply(false)}>
                {t("rules.batchEnable", { n: selectedCount() })}
              </Button>
              <Button size="xs" variant="danger" icon="pause" disabled={batchBusy() || selectedCount() === 0} onClick={() => void batchApply(true)}>
                {t("rules.batchDisable", { n: selectedCount() })}
              </Button>
            </div>
          </div>
          <Show when={filtered().length === 0}>
            <EmptyState icon="filter" title={t("rules.emptyFiltered")} hint={t("rules.emptyFilteredHint")} />
          </Show>
          <Show when={filtered().length > 0}>
            <div class="vtable rules-table">
              <div class="vtable-head rule-grid">
                <span class="cell-check">
                  <input type="checkbox" checked={allSelected()} aria-label={t("rules.selectAll")} onChange={toggleSelectAll} />
                </span>
                <span>{t("rules.enable")}</span>
                <span>#</span>
                <span>{t("rules.type")}</span>
                <span>{t("rules.payload")}</span>
                <span>{t("rules.policy")}</span>
                <span>{t("rules.hitVisual")}</span>
                <span class="num">{t("rules.hits")}</span>
                <span class="num">{t("proxies.nodeActions")}</span>
              </div>
              <div class="vtable-scroll" style={`height: ${listHeight()}px`} onScroll={(event) => setScrollTop(event.currentTarget.scrollTop)}>
                <div style={`height: ${range().totalHeight}px; position: relative`}>
                  <div style={`transform: translateY(${range().offsetY}px)`}>
                    <For each={rows()}>
                      {(rule) => (
                        <div class="vtable-row rule-grid" classList={{ disabled: !!rule.disabled }} style={`height: ${ROW_HEIGHT}px`}>
                          <span class="cell-check">
                            <input
                              type="checkbox"
                              checked={selected().has(rule.index)}
                              aria-label={`${t("rules.selectAll")} #${rule.index}`}
                              onChange={() => toggleSelected(rule.index)}
                            />
                          </span>
                          <span>
                            <Switch
                              checked={!rule.disabled}
                              disabled={busy() === rule.index}
                              ariaLabel={`${ruleZh(rule.type, rule.payload)} ${rule.proxy}`}
                              onChange={() => void toggle(rule)}
                            />
                          </span>
                          <span class="muted">{rule.index}</span>
                          <span><Badge>{rule.type}</Badge></span>
                          <span class="ellipsis mono" title={rule.payload} onDblClick={() => void copyPayload(rule)}>
                            {rule.payload || "-"}
                          </span>
                          <span>
                            <Badge tone={rule.proxy === "REJECT" || rule.proxy === "REJECT-DROP" ? "danger" : rule.proxy === "DIRECT" ? "neutral" : "brand"}>
                              {rule.proxy}
                            </Badge>
                          </span>
                          <span class="hit-cell" title={`${rule.hit_count} / ${maxHits()}`}>
                            <span class="hit-bar"><i style={`width: ${Math.round((rule.hit_count / maxHits()) * 100)}%`} /></span>
                          </span>
                          <span class="num">{rule.hit_count}</span>
                          <span class="row-actions">
                            <Button size="xs" variant="ghost" icon="info" title={t("rules.detail")} onClick={() => setDetail(rule)} />
                            <Button size="xs" variant="ghost" icon="copy" title={t("rules.copyPayload")} onClick={() => void copyPayload(rule)} />
                          </span>
                        </div>
                      )}
                    </For>
                  </div>
                </div>
              </div>
            </div>
          </Show>
        </section>

        <section class="panel rules-providers" aria-labelledby="rule-providers-title">
          <div class="panel-head">
            <h2 id="rule-providers-title">{t("rules.providers")}</h2>
            <span class="muted">{providers().length}</span>
          </div>
          <Show when={providers().length === 0}>
            <EmptyState icon="filter" title={t("rules.emptyProviders")} hint={t("rules.emptyHint")} />
          </Show>
          <div class="provider-list">
            <div class="provider-head">
              <span>{t("rules.providerThProvider")}</span>
              <span class="num">{t("rules.providerThRules")}</span>
              <span>{t("rules.providerThUpdated")}</span>
              <span class="num">{t("rules.providerThActions")}</span>
            </div>
            <For each={providers()}>
              {(provider) => (
                <div class="provider-row">
                  <span class="ellipsis">
                    <b>{provider.name}</b> <Badge>{provider.behavior || provider.type}</Badge>
                  </span>
                  <span class="num muted">{provider.rule_count}</span>
                  <span class="muted">{provider.updated_at ? fmtTime(Date.parse(provider.updated_at)) : "-"}</span>
                  <span class="provider-actions">
                    <Button size="xs" icon="refresh" disabled={providerBusy() === provider.name} onClick={() => void updateProvider(provider.name)}>
                      {t("rules.providerUpdate")}
                    </Button>
                  </span>
                </div>
              )}
            </For>
          </div>
        </section>
      </Show>

      <Dialog
        open={detail() !== null}
        title={t("rules.detail")}
        icon="rules"
        size="md"
        hideCancel
        confirmLabel={t("dialog.close")}
        onCancel={() => setDetail(null)}
        onConfirm={() => setDetail(null)}
      >
        <Show when={detail()}>
          {(rule) => (
            <div class="rule-detail">
              <DetailList
                sections={[
                  {
                    items: [
                      { label: t("rules.detailIndex"), value: String(rule().index) },
                      { label: t("rules.detailType"), value: rule().type },
                      { label: t("rules.detailPolicy"), value: rule().proxy, tone: rule().proxy === "REJECT" ? "danger" : "neutral" },
                      { label: t("rules.detailHits"), value: String(rule().hit_count) },
                      { label: t("rules.detailMiss"), value: String(rule().miss_count) },
                    ],
                  },
                ]}
              />
              <div class="rule-detail-payload">
                <div class="detail-section-head">
                  <h4>{t("rules.detailPayload")}</h4>
                  <Button size="xs" variant="ghost" icon="copy" onClick={() => void copyPayload(rule())}>
                    {t("rules.copyPayload")}
                  </Button>
                </div>
                <pre>{rule().payload || "-"}</pre>
              </div>
            </div>
          )}
        </Show>
      </Dialog>
    </div>
  );
}
