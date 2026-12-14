import { createSignal, For, onMount, Show } from "solid-js";
import { api, type AuditEntry, type ConfigDiff } from "../api";
import { fmtTime } from "../format";

/** 配置页：双模式编辑（原文）+ 校验 + diff + 安全下发 + 审计（P3）。 */
export default function ConfigPage() {
  const [content, setContent] = createSignal("");
  const [original, setOriginal] = createSignal("");
  const [sha, setSha] = createSignal("");
  const [path, setPath] = createSignal("");
  const [error, setError] = createSignal("");
  const [notice, setNotice] = createSignal("");
  const [diff, setDiff] = createSignal<ConfigDiff | null>(null);
  const [history, setHistory] = createSignal<AuditEntry[]>([]);
  const [busy, setBusy] = createSignal(false);

  const load = async () => {
    setError("");
    try {
      const snap = await api.editConfig();
      setContent(snap.content);
      setOriginal(snap.content);
      setSha(snap.sha256);
      setPath(snap.path);
    } catch (err) {
      setError(String(err));
    }
  };
  const loadHistory = async () => {
    try {
      setHistory(await api.configHistory());
    } catch {
      /* 历史读取失败不阻塞编辑 */
    }
  };
  onMount(() => {
    void load();
    void loadHistory();
  });

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await fn();
    } catch (err) {
      setError(String(err));
    } finally {
      setBusy(false);
    }
  };

  const validate = () =>
    run(async () => {
      await api.validateConfig(content());
      setNotice("校验通过（L1 + mihomo -t）");
    });

  const makeDiff = () =>
    run(async () => {
      setDiff(await api.diffConfig(content()));
    });

  const apply = () =>
    run(async () => {
      if (!confirm("应用配置到 live 并热重载？失败会自动回滚。")) return;
      const res = await api.applyConfig(content());
      setNotice(res.message);
      if (res.applied && !res.rolled_back) {
        setOriginal(content());
        setSha(res.sha256_after);
        setDiff(null);
      }
      await loadHistory();
    });

  const reset = () => {
    setContent(original());
    setDiff(null);
    setNotice("已恢复为当前 live 内容");
  };

  return (
    <div class="page config-page">
      <div class="page-head">
        <h2>配置</h2>
        <p class="sub">
          {path() || "live 配置"} · sha {sha().slice(0, 12) || "-"} · 应用前会做 L1 +
          mihomo -t 校验，失败自动回滚（P3 仅编辑 live 配置，下次 mirage sync 会按输入重新渲染）
        </p>
      </div>

      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <Show when={notice()}>
        <div class="notice-banner">{notice()}</div>
      </Show>

      <div class="config-toolbar">
        <button type="button" onClick={() => void validate()} disabled={busy()}>
          校验
        </button>
        <button type="button" onClick={() => void makeDiff()} disabled={busy()}>
          生成 diff
        </button>
        <button type="button" onClick={() => void apply()} disabled={busy()}>
          应用并热重载
        </button>
        <button type="button" onClick={reset} disabled={busy()}>
          恢复
        </button>
      </div>

      <textarea
        class="config-editor"
        spellcheck={false}
        value={content()}
        onInput={(e) => setContent(e.currentTarget.value)}
      />

      <Show when={diff()}>
        {(d) => (
          <section class="panel">
            <h3>
              diff（新增 {d().added} 行 / 删除 {d().removed} 行）
            </h3>
            <pre class="config-diff">{d().unified || "（内容相同）"}</pre>
          </section>
        )}
      </Show>

      <section class="panel">
        <h3>下发审计</h3>
        <table class="data-table">
          <thead>
            <tr>
              <th>时间</th>
              <th>actor</th>
              <th>结果</th>
              <th>sha 变化</th>
              <th>说明</th>
            </tr>
          </thead>
          <tbody>
            <For each={history()}>
              {(item) => (
                <tr>
                  <td class="mono">{fmtTime(item.time)}</td>
                  <td>{item.actor}</td>
                  <td>
                    <span class={`log-level ${item.result === "applied" ? "info" : "warning"}`}>{item.result}</span>
                  </td>
                  <td class="mono">
                    {(item.sha256_before ?? "-").slice(0, 8)} → {(item.sha256_after ?? "-").slice(0, 8)}
                  </td>
                  <td class="cell-ellipsis" title={item.message}>
                    {item.message ?? "-"}
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={history().length === 0}>
          <p class="empty">暂无下发记录</p>
        </Show>
      </section>
    </div>
  );
}
