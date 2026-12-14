import { createMemo, createSignal, For, onMount, Show } from "solid-js";
import { api, type Provider, type ProviderDetail, type Proxy } from "../api";
import { t } from "../i18n";
import { fmtTime } from "../format";
import { Badge, Button, DetailList, Dialog, EmptyState, Input, Select, SkeletonRows, toast } from "../components/ui";
import { persistedChoice } from "../persist";

// 代理页：分组切换、节点测速、provider 更新/健康检查（P2 交互）。
export default function ProxiesPage() {
  const [proxies, setProxies] = createSignal<Proxy[]>([]);
  const [providers, setProviders] = createSignal<Provider[]>([]);
  const [delays, setDelays] = createSignal<Record<string, string>>({});
  const [busy, setBusy] = createSignal("");
  const [error, setError] = createSignal("");
  const [loading, setLoading] = createSignal(true);
  const [query, setQuery] = createSignal("");
  const [sortMode, setSortMode] = persistedChoice("mirage.proxies.sort", "default", ["default", "delay", "name"] as const);
  const [groupTesting, setGroupTesting] = createSignal("");
  const [detail, setDetail] = createSignal<ProviderDetail | null>(null);
  const [detailBusy, setDetailBusy] = createSignal("");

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

  const load = async () => {
    setLoading(true);
    try {
      const [p, prov] = await Promise.all([api.proxies(), api.providers().catch(() => [])]);
      setProxies(p);
      setProviders(prov);
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setLoading(false);
    }
  };
  onMount(load);

  const groups = () => proxies().filter((p) => p.group);
  const allNodes = () => proxies().filter((p) => !p.group);
  const nodes = createMemo(() => {
    const q = query().trim().toLowerCase();
    const list = q ? allNodes().filter((n) => n.name.toLowerCase().includes(q)) : allNodes().slice();
    if (sortMode() === "delay") {
      list.sort((a, b) => (a.alive ? a.delay : 1 << 30) - (b.alive ? b.delay : 1 << 30) || a.name.localeCompare(b.name));
    } else if (sortMode() === "name") {
      list.sort((a, b) => a.name.localeCompare(b.name));
    }
    return list;
  });
  const aliveCount = createMemo(() => allNodes().filter((n) => n.alive).length);

  const select = async (group: string, name: string) => {
    setBusy(group);
    setError("");
    try {
      await api.selectProxy(group, name);
      await load();
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setBusy("");
    }
  };

  const testDelay = async (name: string) => {
    setBusy(`delay:${name}`);
    try {
      const result = await api.testDelay(name);
      setDelays({ ...delays(), [name]: result.error ? t("proxies.delayFail", { err: result.error }) : `${result.delay} ms` });
    } catch (e: unknown) {
      setDelays({ ...delays(), [name]: String(e) });
    } finally {
      setBusy("");
    }
  };

  const updateProvider = async (name: string) => {
    setBusy(`provider:${name}`);
    setError("");
    try {
      await api.updateProvider(name);
      toast(t("proxies.updateTriggered"), "ok");
      await load();
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setBusy("");
    }
  };

  const healthcheckProvider = async (name: string) => {
    setBusy(`health:${name}`);
    setError("");
    try {
      await api.healthcheckProvider(name);
      toast(t("proxies.healthTriggered"), "ok");
      await load();
    } catch (e: unknown) {
      setError(String(e));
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
      await load();
    } catch (e: unknown) {
      setError(String(e));
      toast(t("proxies.groupTestFailed"), "danger");
    } finally {
      setGroupTesting("");
    }
  };

  const sortOptions = [
    { value: "default", label: t("proxies.sortName") },
    { value: "delay", label: t("proxies.sortDelay") },
  ];

  return (
    <div class="page">
      <div class="page-head">
        <div>
          <h2>{t("tab.proxies")}</h2>
          <p class="sub">{t("pages.proxiesSub")}</p>
        </div>
      </div>
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <Show when={loading()}>
        <div class="panel">
          <SkeletonRows rows={6} />
        </div>
      </Show>
      <Show when={!loading()}>
      <section class="panel">
        <div class="panel-head">
          <h2>{t("proxies.groups")}</h2>
          <span class="muted">{t("proxies.groupsCount", { n: groups().length })}</span>
        </div>
        <div class="proxy-groups">
          {groups().map((g) => (
            <div class="proxy-group">
              <div class="proxy-group-head">
                <b>{g.name}</b>
                <span class="group-actions">
                  <Badge>{g.type}</Badge>
                  <Button size="xs" variant="ghost" icon="gauge" disabled={groupTesting() === g.name} onClick={() => void testGroup(g.name)}>
                    {groupTesting() === g.name ? t("proxies.testingGroup") : t("proxies.testGroup")}
                  </Button>
                </span>
              </div>
              <div class="muted">{t("proxies.current", { name: g.now ?? "-" })}</div>
              <Show when={g.type === "select"}>
                <Select
                  value={g.now ?? ""}
                  disabled={busy() === g.name}
                  ariaLabel={t("proxies.current", { name: g.name })}
                  options={groupOptions(g.now, nodes())}
                  onChange={(value) => void select(g.name, value)}
                />
              </Show>
            </div>
          ))}
        </div>
      </section>
      <section class="panel">
        <div class="panel-head">
          <h2>{t("proxies.nodes")}</h2>
          <div class="toolbar-inline">
            <Input id="page-search" size="sm" value={query()} icon="search" placeholder={t("proxies.filterPlaceholder")} ariaLabel={t("proxies.filterPlaceholder")} onInput={setQuery} />
            <Select value={sortMode()} options={sortOptions} size="sm" ariaLabel={t("proxies.sortName")} onChange={setSortMode} />
            <span class="muted">{t("proxies.alive", { alive: aliveCount(), total: allNodes().length })}</span>
          </div>
        </div>
        <Show when={nodes().length === 0}>
          <EmptyState icon="info" title={t("proxies.empty")} hint={t("proxies.emptyHint")} />
        </Show>
        <div class="node-grid">
          {nodes().map((n) => (
            <div class="node-card" classList={{ dead: !n.alive }}>
              <div class="node-name">{n.name}</div>
              <div class="muted">
                {n.type} ·{" "}
                <Badge tone={n.alive ? "ok" : "danger"}>{n.alive ? `${n.delay} ms` : t("proxies.unavailable")}</Badge>
              </div>
              <div class="node-actions">
                <Button size="xs" icon="gauge" disabled={busy() === `delay:${n.name}`} onClick={() => void testDelay(n.name)}>
                  {delays()[n.name] ?? t("proxies.test")}
                </Button>
              </div>
            </div>
          ))}
        </div>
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
              <span>{t("proxies.providerThNodes")}</span>
              <span>{t("proxies.providerThUpdated")}</span>
              <span>{t("proxies.providerThActions")}</span>
            </div>
            {providers().map((p) => (
              <div class="provider-row">
                <span class="ellipsis">
                  <b>{p.name}</b> <Badge>{p.vehicle_type || p.type}</Badge>
                </span>
                <span class="muted">{t("proxies.providerCount", { n: p.proxy_count })}</span>
                <span class="muted">{p.updated_at ? t("proxies.updatedAt", { time: fmtProviderTime(p.updated_at) }) : "-"}</span>
                <span class="provider-actions">
                  <Button size="xs" variant="ghost" icon="info" disabled={detailBusy() === p.name} onClick={() => void openProvider(p.name)}>
                    {t("proxies.providerDetail")}
                  </Button>
                  <Button size="xs" icon="refresh" disabled={busy() === `provider:${p.name}`} onClick={() => void updateProvider(p.name)}>
                    {t("proxies.update")}
                  </Button>
                  <Button size="xs" variant="ghost" icon="shield" disabled={busy() === `health:${p.name}`} onClick={() => void healthcheckProvider(p.name)}>
                    {t("proxies.healthcheck")}
                  </Button>
                </span>
              </div>
            ))}
          </div>
        </section>
      </Show>
      </Show>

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
                      {
                        label: t("proxies.providerUpdated"),
                        value: d().updated_at ? fmtProviderTime(d().updated_at ?? "") : "-",
                      },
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

// groupOptions：节点 + DIRECT；若分组当前值是内置策略（如"自动"）则补进选项。
function groupOptions(current: string | undefined, nodes: { name: string }[]): { value: string; label: string }[] {
  const list = nodes.map((n) => ({ value: n.name, label: n.name }));
  if (current && !list.some((item) => item.value === current)) {
    list.unshift({ value: current, label: current });
  }
  list.push({ value: "DIRECT", label: "DIRECT" });
  return list;
}

function fmtProviderTime(value: string): string {
  const ts = Date.parse(value);
  return Number.isNaN(ts) ? value : fmtTime(ts);
}
