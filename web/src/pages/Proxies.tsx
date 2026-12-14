import { createSignal, onMount, Show } from "solid-js";
import { api, type Provider, type Proxy } from "../api";
import { t } from "../i18n";

// 代理页：分组切换、节点测速、provider 更新/健康检查（P2 交互）。
export default function ProxiesPage() {
  const [proxies, setProxies] = createSignal<Proxy[]>([]);
  const [providers, setProviders] = createSignal<Provider[]>([]);
  const [delays, setDelays] = createSignal<Record<string, string>>({});
  const [busy, setBusy] = createSignal("");
  const [error, setError] = createSignal("");

  const load = async () => {
    try {
      const [p, prov] = await Promise.all([api.proxies(), api.providers().catch(() => [])]);
      setProxies(p);
      setProviders(prov);
    } catch (e: unknown) {
      setError(String(e));
    }
  };
  onMount(load);

  const groups = () => proxies().filter((p) => p.group);
  const nodes = () => proxies().filter((p) => !p.group);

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
      await load();
    } catch (e: unknown) {
      setError(String(e));
    } finally {
      setBusy("");
    }
  };

  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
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
                <span class="tag">{g.type}</span>
              </div>
              <div class="muted">{t("proxies.current", { name: g.now ?? "-" })}</div>
              <Show when={g.type === "select"}>
                <select
                  class="input"
                  disabled={busy() === g.name}
                  value={g.now ?? ""}
                  onChange={(e) => select(g.name, e.currentTarget.value)}
                >
                  {nodes().map((n) => (
                    <option value={n.name}>{n.name}</option>
                  ))}
                  <option value="DIRECT">DIRECT</option>
                </select>
              </Show>
            </div>
          ))}
        </div>
      </section>
      <section class="panel">
        <div class="panel-head">
          <h2>{t("proxies.nodes")}</h2>
          <span class="muted">{t("proxies.nodesCount", { n: nodes().length })}</span>
        </div>
        <div class="node-grid">
          {nodes().map((n) => (
            <div class="node-card" classList={{ dead: !n.alive }}>
              <div class="node-name">{n.name}</div>
              <div class="muted">
                {n.type} · {n.alive ? `${n.delay} ms` : t("proxies.unavailable")}
              </div>
              <div class="node-actions">
                <button
                  class="btn btn-xs"
                  disabled={busy() === `delay:${n.name}`}
                  onClick={() => testDelay(n.name)}
                >
                  {delays()[n.name] ?? t("proxies.test")}
                </button>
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
            {providers().map((p) => (
              <div class="provider-row">
                <span class="ellipsis">
                  <b>{p.name}</b> <span class="tag">{p.vehicle_type || p.type}</span>
                </span>
                <span class="muted">{t("proxies.providerCount", { n: p.proxy_count })}</span>
                <span class="muted">{p.updated_at ? t("proxies.updatedAt", { time: p.updated_at }) : "-"}</span>
                <span class="provider-actions">
                  <button
                    class="btn btn-xs"
                    disabled={busy() === `provider:${p.name}`}
                    onClick={() => updateProvider(p.name)}
                  >
                    {t("proxies.update")}
                  </button>
                  <button
                    class="btn btn-xs btn-ghost"
                    disabled={busy() === `health:${p.name}`}
                    onClick={() => healthcheckProvider(p.name)}
                  >
                    {t("proxies.healthcheck")}
                  </button>
                </span>
              </div>
            ))}
          </div>
        </section>
      </Show>
    </div>
  );
}
