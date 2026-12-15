import { createMemo, createSignal, For, onMount, Show } from "solid-js";
import { api, type Provider, type ProviderDetail, type Proxy } from "../api";
import { t } from "../i18n";
import { fmtTime } from "../format";
import { virtualRange } from "../virtual";
import { Badge, Button, DetailList, Dialog, EmptyState, Icon, Input, Select, SkeletonRows, StatCard, toast } from "../components/ui";
import { persistedChoice } from "../persist";

const ROW_HEIGHT = 44;
const VIEWPORT = 432;
const FAV_KEY = "mirage.proxies.favorites";

type SortMode = "default" | "delay" | "name" | "type";

function readFavorites(): Set<string> {
  try {
    const raw = localStorage.getItem(FAV_KEY);
    const list = raw ? (JSON.parse(raw) as unknown) : [];
    return new Set(Array.isArray(list) ? list.filter((item): item is string => typeof item === "string") : []);
  } catch {
    return new Set();
  }
}

function writeFavorites(favorites: Set<string>) {
  localStorage.setItem(FAV_KEY, JSON.stringify([...favorites]));
}

/** 有上限的并发映射（批量测速用，避免一次性打满请求）。 */
async function mapLimit<T>(items: T[], limit: number, fn: (item: T) => Promise<void>) {
  let cursor = 0;
  const workers = Array.from({ length: Math.min(limit, items.length) }, async () => {
    while (cursor < items.length) {
      const item = items[cursor];
      cursor += 1;
      await fn(item);
    }
  });
  await Promise.all(workers);
}

// 代理页：KPI、分组卡、虚拟化节点表（搜索/类型/收藏/排序/多选/批量测速/详情）与 Provider 管理。
export default function ProxiesPage() {
  const [proxies, setProxies] = createSignal<Proxy[]>([]);
  const [providers, setProviders] = createSignal<Provider[]>([]);
  const [delays, setDelays] = createSignal<Record<string, string>>({});
  const [busy, setBusy] = createSignal("");
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(true);
  const [query, setQuery] = createSignal("");
  const [typeFilter, setTypeFilter] = createSignal("all");
  const [sortMode, setSortMode] = persistedChoice<SortMode>("mirage.proxies.sort", "default", ["default", "delay", "name", "type"] as const);
  const [favorites, setFavorites] = createSignal<Set<string>>(readFavorites());
  const [selected, setSelected] = createSignal<Set<string>>(new Set());
  const [scrollTop, setScrollTop] = createSignal(0);
  const [groupTesting, setGroupTesting] = createSignal("");
  const [batch, setBatch] = createSignal({ running: false, done: 0, total: 0 });
  const [detail, setDetail] = createSignal<ProviderDetail | null>(null);
  const [detailBusy, setDetailBusy] = createSignal("");
  const [nodeDetail, setNodeDetail] = createSignal<Proxy | null>(null);

  const load = async () => {
    setLoading(true);
    try {
      const [list, prov] = await Promise.all([api.proxies(), api.providers().catch(() => [])]);
      setProxies(list);
      setProviders(prov);
      setError("");
    } catch (err) {
      setError(String(err));
    } finally {
      setLoading(false);
    }
  };
  onMount(() => void load());

  const groups = () => proxies().filter((proxy) => proxy.group);
  const allNodes = () => proxies().filter((proxy) => !proxy.group);
  const types = createMemo(() => [...new Set(allNodes().map((node) => node.type).filter(Boolean))].sort());
  const aliveNodes = createMemo(() => allNodes().filter((node) => node.alive));
  const avgDelay = createMemo(() => {
    const values = aliveNodes()
      .map((node) => node.delay)
      .filter((delay) => delay > 0)
      .sort((a, b) => a - b);
    if (values.length === 0) return 0;
    const mid = Math.floor(values.length / 2);
    return values.length % 2 === 0 ? Math.round((values[mid - 1] + values[mid]) / 2) : values[mid];
  });

  const nodes = createMemo(() => {
    const q = query().trim().toLowerCase();
    const type = typeFilter();
    const list = allNodes().filter((node) => {
      if (type !== "all" && node.type !== type) return false;
      return !q || node.name.toLowerCase().includes(q);
    });
    const favs = favorites();
    const mode = sortMode();
    if (mode === "delay") {
      return list.slice().sort((a, b) => (a.alive ? a.delay : 1 << 30) - (b.alive ? b.delay : 1 << 30) || a.name.localeCompare(b.name));
    }
    if (mode === "name") return list.slice().sort((a, b) => a.name.localeCompare(b.name));
    if (mode === "type") return list.slice().sort((a, b) => a.type.localeCompare(b.type) || a.name.localeCompare(b.name));
    return list.slice().sort((a, b) => Number(favs.has(b.name)) - Number(favs.has(a.name)) || (a.alive ? a.delay : 1 << 30) - (b.alive ? b.delay : 1 << 30));
  });

  const listHeight = createMemo(() => Math.min(VIEWPORT, Math.max(ROW_HEIGHT + 2, nodes().length * ROW_HEIGHT + 2)));
  const range = createMemo(() => virtualRange(nodes().length, scrollTop(), listHeight(), ROW_HEIGHT));
  const rows = createMemo(() => nodes().slice(range().start, range().end));
  const selectedCount = () => selected().size;
  const allSelected = () => nodes().length > 0 && nodes().every((node) => selected().has(node.name));

  const toggleFavorite = (name: string) => {
    const next = new Set(favorites());
    if (next.has(name)) next.delete(name);
    else next.add(name);
    setFavorites(next);
    writeFavorites(next);
  };

  const toggleSelected = (name: string) => {
    const next = new Set(selected());
    if (next.has(name)) next.delete(name);
    else next.add(name);
    setSelected(next);
  };

  const toggleSelectAll = () => {
    if (allSelected()) {
      setSelected(new Set<string>());
      return;
    }
    setSelected(new Set(nodes().map((node) => node.name)));
  };

  const applyDelays = (entries: [string, string][]) => {
    const next = { ...delays() };
    for (const [name, value] of entries) next[name] = value;
    setDelays(next);
  };

  const testDelay = async (name: string) => {
    setBusy(`delay:${name}`);
    try {
      const result = await api.testDelay(name);
      applyDelays([[name, result.error ? t("proxies.delayFail", { err: result.error }) : `${result.delay} ms`]]);
    } catch (err) {
      applyDelays([[name, String(err)]]);
    } finally {
      setBusy("");
    }
  };

  const batchTest = async (names: string[]) => {
    if (names.length === 0 || batch().running) return;
    setBatch({ running: true, done: 0, total: names.length });
    let done = 0;
    const entries: [string, string][] = [];
    try {
      await mapLimit(names, 4, async (name) => {
        try {
          const result = await api.testDelay(name);
          entries.push([name, result.error ? t("proxies.delayFail", { err: result.error }) : `${result.delay} ms`]);
        } catch (err) {
          entries.push([name, String(err)]);
        } finally {
          done += 1;
          setBatch({ running: true, done, total: names.length });
          if (entries.length >= 8) {
            applyDelays(entries.splice(0, entries.length));
          }
        }
      });
      applyDelays(entries);
      toast(t("proxies.batchDone", { n: names.length }), "ok");
    } finally {
      setBatch({ running: false, done, total: names.length });
      setBusy("");
    }
  };

  const select = async (group: string, name: string) => {
    setBusy(group);
    setError("");
    try {
      await api.selectProxy(group, name);
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy("");
    }
  };

  const testGroup = async (name: string) => {
    setGroupTesting(name);
    setError("");
    try {
      const result = await api.groupDelay(name);
      const next = { ...delays() };
      Object.entries(result).forEach(([node, delay]) => {
        next[node] = delay > 0 ? `${delay} ms` : t("proxies.unavailable");
      });
      setDelays(next);
      toast(t("proxies.groupTestDone"), "ok");
    } catch (err) {
      setError(String(err));
      toast(t("proxies.groupTestFailed"), "danger");
    } finally {
      setGroupTesting("");
    }
  };

  const updateProvider = async (name: string) => {
    setBusy(`provider:${name}`);
    try {
      await api.updateProvider(name);
      toast(t("proxies.updateTriggered"), "ok");
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy("");
    }
  };

  const healthcheckProvider = async (name: string) => {
    setBusy(`health:${name}`);
    try {
      await api.healthcheckProvider(name);
      toast(t("proxies.healthTriggered"), "ok");
      await load();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy("");
    }
  };

  const openProvider = async (name: string) => {
    setDetailBusy(name);
    try {
      setDetail(await api.providerDetail(name));
    } catch (err) {
      toast(String(err), "danger");
    } finally {
      setDetailBusy("");
    }
  };

  const typeOptions = () => [{ value: "all", label: t("proxies.typeAll") }, ...types().map((type) => ({ value: type, label: type }))];
  const sortOptions = [
    { value: "default", label: t("proxies.sortDefault") },
    { value: "delay", label: t("proxies.sortDelay") },
    { value: "name", label: t("proxies.sortName") },
    { value: "type", label: t("proxies.sortType") },
  ];

  return (
    <div class="page proxies-page">
      <div class="page-head">
        <div>
          <h2>{t("tab.proxies")}</h2>
          <p class="sub">{t("pages.proxiesSub")}</p>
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
          <StatCard label={t("proxies.kpiGroups")} value={groups().length} icon="layers" tone="var(--brand)" sub={t("proxies.kpiGroupsSub")} />
          <StatCard label={t("proxies.kpiNodes")} value={allNodes().length} icon="server" tone="var(--chart-cat-1)" sub={t("proxies.kpiNodesSub")} />
          <StatCard label={t("proxies.kpiAlive")} value={aliveNodes().length} icon="check" tone="var(--up)" sub={t("proxies.aliveOf", { total: allNodes().length })} />
          <StatCard label={t("proxies.kpiDelay")} value={avgDelay() > 0 ? avgDelay() : "-"} unit={avgDelay() > 0 ? "ms" : undefined} icon="gauge" tone="var(--warn)" sub={t("proxies.kpiDelaySub")} />
        </div>

        <section class="panel">
          <div class="panel-head">
            <h2>{t("proxies.groups")}</h2>
            <span class="muted">{t("proxies.groupsCount", { n: groups().length })}</span>
          </div>
          <div class="proxy-groups">
            <For each={groups()}>
              {(group) => (
                <div class="group-card">
                  <div class="group-card-head">
                    <b>{group.name}</b>
                    <Badge>{group.type}</Badge>
                    <Button
                      size="xs"
                      variant="ghost"
                      icon="gauge"
                      disabled={groupTesting() === group.name}
                      onClick={() => void testGroup(group.name)}
                    >
                      {groupTesting() === group.name ? t("proxies.testingGroup") : t("proxies.testGroup")}
                    </Button>
                  </div>
                  <div class="group-current">
                    {t("proxies.currentLabel")} <b>{group.now ?? "-"}</b>
                  </div>
                  <Show when={group.type === "select"}>
                    <Select
                      value={group.now ?? ""}
                      disabled={busy() === group.name}
                      ariaLabel={t("proxies.current", { name: group.name })}
                      options={groupOptions(group.now, allNodes())}
                      onChange={(value) => void select(group.name, value)}
                    />
                  </Show>
                </div>
              )}
            </For>
          </div>
        </section>

        <section class="panel">
          <div class="panel-head">
            <div class="head-stack">
              <h2>{t("proxies.nodes")}</h2>
              <span class="card-subline muted">
                {t("proxies.nodesSummary", { total: allNodes().length, alive: aliveNodes().length })} · {t("proxies.favoritesCount", { n: favorites().size })}
              </span>
            </div>
            <div class="toolbar-inline">
              <Input
                id="page-search"
                size="sm"
                value={query()}
                icon="search"
                placeholder={t("proxies.filterPlaceholder")}
                ariaLabel={t("proxies.filterPlaceholder")}
                onInput={(value) => {
                  setQuery(value);
                  setScrollTop(0);
                }}
              />
              <Select value={typeFilter()} options={typeOptions()} size="sm" ariaLabel={t("proxies.typeFilter")} onChange={setTypeFilter} />
              <Select value={sortMode()} options={sortOptions} size="sm" ariaLabel={t("proxies.sort")} onChange={setSortMode} />
              <Button size="xs" variant="ghost" icon="check" disabled={nodes().length === 0} onClick={toggleSelectAll}>
                {allSelected() ? t("proxies.clearSelection") : t("proxies.selectAll")}
              </Button>
              <Button
                size="xs"
                icon="gauge"
                disabled={batch().running || selectedCount() === 0}
                onClick={() => void batchTest([...selected()])}
              >
                {batch().running && batch().total > 0
                  ? t("proxies.batchProgress", { done: batch().done, total: batch().total })
                  : t("proxies.batchTest", { n: selectedCount() })}
              </Button>
            </div>
          </div>
          <Show when={nodes().length === 0}>
            <EmptyState icon="info" title={t("proxies.empty")} hint={t("proxies.emptyHint")} />
          </Show>
          <Show when={nodes().length > 0}>
            <div class="vtable nodes-table">
              <div class="vtable-head node-row">
                <span class="cell-check">
                  <input type="checkbox" checked={allSelected()} aria-label={t("proxies.selectAll")} onChange={toggleSelectAll} />
                </span>
                <span />
                <span>{t("proxies.nodeName")}</span>
                <span>{t("proxies.nodeType")}</span>
                <span class="num">{t("proxies.nodeDelay")}</span>
                <span>{t("proxies.nodeStatus")}</span>
                <span class="num">{t("proxies.nodeActions")}</span>
              </div>
              <div class="vtable-scroll" style={`height: ${listHeight()}px`} onScroll={(event) => setScrollTop(event.currentTarget.scrollTop)}>
                <div style={`height: ${range().totalHeight}px; position: relative`}>
                  <div style={`transform: translateY(${range().offsetY}px)`}>
                    <For each={rows()}>
                      {(node) => (
                        <div class="vtable-row node-row" style={`height: ${ROW_HEIGHT}px`}>
                          <span class="cell-check">
                            <input
                              type="checkbox"
                              checked={selected().has(node.name)}
                              aria-label={`${t("proxies.selectNode")} ${node.name}`}
                              onChange={() => toggleSelected(node.name)}
                            />
                          </span>
                          <button
                            type="button"
                            class="icon-btn star-btn"
                            classList={{ starred: favorites().has(node.name) }}
                            aria-pressed={favorites().has(node.name)}
                            aria-label={t("proxies.favorite")}
                            title={t("proxies.favorite")}
                            onClick={() => toggleFavorite(node.name)}
                          >
                            <Icon name="star" size={15} />
                          </button>
                          <span class="ellipsis" title={node.name}>{node.name}</span>
                          <span><Badge>{node.type || "-"}</Badge></span>
                          <span class="num mono">{delays()[node.name] ?? (node.delay > 0 ? `${node.delay} ms` : "-")}</span>
                          <span>
                            <Badge tone={node.alive ? "ok" : "danger"}>{node.alive ? t("proxies.statusAlive") : t("proxies.statusDead")}</Badge>
                          </span>
                          <span class="row-actions">
                            <Button size="xs" variant="ghost" icon="info" title={t("proxies.nodeDetail")} onClick={() => setNodeDetail(node)} />
                            <Button size="xs" variant="ghost" icon="gauge" disabled={busy() === `delay:${node.name}`} onClick={() => void testDelay(node.name)}>
                              {t("proxies.test")}
                            </Button>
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

        <Show when={providers().length > 0}>
          <section class="panel">
            <div class="panel-head">
              <h2>{t("proxies.provider")}</h2>
              <span class="muted">{t("proxies.groupsCount", { n: providers().length })}</span>
            </div>
            <div class="provider-list">
              <div class="provider-head">
                <span>{t("proxies.providerThProvider")}</span>
                <span class="num">{t("proxies.providerThNodes")}</span>
                <span>{t("proxies.providerThUpdated")}</span>
                <span class="num">{t("proxies.providerThActions")}</span>
              </div>
              <For each={providers()}>
                {(provider) => (
                  <div class="provider-row">
                    <span class="ellipsis">
                      <b>{provider.name}</b> <Badge>{provider.vehicle_type || provider.type}</Badge>
                    </span>
                    <span class="num muted">{t("proxies.providerCount", { n: provider.proxy_count })}</span>
                    <span class="muted">{provider.updated_at ? t("proxies.updatedAt", { time: fmtProviderTime(provider.updated_at) }) : "-"}</span>
                    <span class="provider-actions">
                      <Button size="xs" variant="ghost" icon="info" disabled={detailBusy() === provider.name} onClick={() => void openProvider(provider.name)}>
                        {t("proxies.providerDetail")}
                      </Button>
                      <Button size="xs" icon="refresh" disabled={busy() === `provider:${provider.name}`} onClick={() => void updateProvider(provider.name)}>
                        {t("proxies.update")}
                      </Button>
                      <Button size="xs" variant="ghost" icon="shield" disabled={busy() === `health:${provider.name}`} onClick={() => void healthcheckProvider(provider.name)}>
                        {t("proxies.healthcheck")}
                      </Button>
                    </span>
                  </div>
                )}
              </For>
            </div>
          </section>
        </Show>
      </Show>

      <Dialog
        open={nodeDetail() !== null}
        title={t("proxies.nodeDetail")}
        icon="server"
        size="sm"
        hideCancel
        confirmLabel={t("dialog.close")}
        onCancel={() => setNodeDetail(null)}
        onConfirm={() => setNodeDetail(null)}
      >
        <Show when={nodeDetail()}>
          {(node) => (
            <DetailList
              sections={[
                {
                  items: [
                    { label: t("proxies.nodeName"), value: node().name },
                    { label: t("proxies.nodeType"), value: node().type || "-" },
                    { label: t("proxies.nodeDelay"), value: delays()[node().name] ?? (node().delay > 0 ? `${node().delay} ms` : "-"), mono: true },
                    { label: t("proxies.nodeStatus"), value: node().alive ? t("proxies.statusAlive") : t("proxies.statusDead") },
                    { label: t("proxies.favorite"), value: favorites().has(node().name) ? t("common.yes") : t("common.no") },
                  ],
                },
              ]}
            />
          )}
        </Show>
      </Dialog>

      <Dialog
        open={detail() !== null}
        title={t("proxies.providerDetailTitle")}
        icon="link"
        confirmIcon="close"
        subtitle={detail() ? `${detail()!.name} · ${detail()!.vehicle_type || detail()!.type || "-"}` : undefined}
        confirmLabel={t("dialog.close")}
        hideCancel
        size="lg"
        onCancel={() => setDetail(null)}
        onConfirm={() => setDetail(null)}
      >
        <Show when={detail()} fallback={<p class="muted">{t("proxies.providerEmpty")}</p>}>
          {(d) => (
            <div class="provider-detail">
              <DetailList
                sections={[
                  {
                    title: t("proxies.providerSummary"),
                    items: [
                      { label: t("proxies.providerType"), value: d().type || "-" },
                      { label: t("proxies.providerVehicle"), value: d().vehicle_type || "-" },
                      { label: t("proxies.providerTestUrl"), value: d().test_url || "-", mono: true },
                      { label: t("proxies.providerUpdated"), value: d().updated_at ? fmtProviderTime(d().updated_at ?? "") : "-" },
                      { label: t("proxies.providerCountLabel"), value: `${d().proxies.length}` },
                    ],
                  },
                ]}
              />
              <div class="provider-nodes">
                <div class="detail-section-head">
                  <h4>{t("proxies.providerNodes")}</h4>
                  <span class="muted">{d().proxies.length}</span>
                </div>
                <div class="provider-node-head">
                  <span>{t("proxies.nodeName")}</span>
                  <span>{t("proxies.nodeType")}</span>
                  <span class="num">{t("proxies.nodeDelay")}</span>
                </div>
                <div class="provider-node-list">
                  <For each={d().proxies}>
                    {(proxy) => (
                      <div class="provider-node-row">
                        <span class="ellipsis">{proxy.name}</span>
                        <span class="muted">{proxy.type || "-"}</span>
                        <span class="num">
                          <Badge tone={proxy.alive ? (proxy.delay ? "ok" : "warn") : "danger"}>
                            {proxy.alive ? (proxy.delay ? `${proxy.delay} ms` : t("proxies.alive")) : t("proxies.dead")}
                          </Badge>
                        </span>
                      </div>
                    )}
                  </For>
                </div>
              </div>
            </div>
          )}
        </Show>
      </Dialog>
    </div>
  );
}

function groupOptions(current: string | undefined, nodes: { name: string }[]): { value: string; label: string }[] {
  const list = nodes.map((node) => ({ value: node.name, label: node.name }));
  if (current && !list.some((item) => item.value === current)) list.unshift({ value: current, label: current });
  list.push({ value: "DIRECT", label: "DIRECT" });
  return list;
}

function fmtProviderTime(value: string): string {
  const ts = Date.parse(value);
  return Number.isNaN(ts) ? value : fmtTime(ts);
}
