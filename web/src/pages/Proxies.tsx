import { createSignal, onMount, Show } from "solid-js";
import { api, type Proxy } from "../api";

// 代理页：分组当前选择 + 节点延迟（P1 只读，P2 加切换/测速）。
export default function ProxiesPage() {
  const [proxies, setProxies] = createSignal<Proxy[]>([]);
  const [error, setError] = createSignal("");
  onMount(() => {
    api
      .proxies()
      .then(setProxies)
      .catch((e: unknown) => setError(String(e)));
  });
  const groups = () => proxies().filter((p) => p.group);
  const nodes = () => proxies().filter((p) => !p.group);
  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <section class="panel">
        <div class="panel-head">
          <h2>分组</h2>
          <span class="muted">{groups().length} 个</span>
        </div>
        <div class="proxy-groups">
          {groups().map((g) => (
            <div class="proxy-group">
              <div class="proxy-group-head">
                <b>{g.name}</b>
                <span class="tag">{g.type}</span>
              </div>
              <div class="muted">当前：{g.now ?? "-"}</div>
            </div>
          ))}
        </div>
      </section>
      <section class="panel">
        <div class="panel-head">
          <h2>节点</h2>
          <span class="muted">{nodes().length} 个</span>
        </div>
        <div class="node-grid">
          {nodes().map((n) => (
            <div class="node-card" classList={{ dead: !n.alive }}>
              <div class="node-name">{n.name}</div>
              <div class="muted">
                {n.type} · {n.alive ? `${n.delay} ms` : "不可用"}
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
