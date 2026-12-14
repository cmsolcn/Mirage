import { createSignal, onMount, Show } from "solid-js";
import { api, type Rule } from "../api";
import { ruleZh } from "../format";

// 规则页：只读规则列表（P2 起支持启停）。
export default function RulesPage() {
  const [rules, setRules] = createSignal<Rule[]>([]);
  const [error, setError] = createSignal("");
  onMount(() => {
    api
      .rules()
      .then(setRules)
      .catch((e: unknown) => setError(String(e)));
  });
  return (
    <div class="page">
      <Show when={error()}>
        <div class="error-banner">{error()}</div>
      </Show>
      <section class="panel">
        <div class="panel-head">
          <h2>规则</h2>
          <span class="muted">{rules().length} 条</span>
        </div>
        <div class="rule-head">
          <span>#</span>
          <span>类型</span>
          <span>策略</span>
        </div>
        <div class="rule-list">
          {rules().map((r, i) => (
            <div class="rule-row">
              <span class="muted">{i + 1}</span>
              <span class="ellipsis">{ruleZh(r.type, r.payload)}</span>
              <span>{r.proxy}</span>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
