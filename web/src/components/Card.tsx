import type { JSX } from "solid-js";

// 指标卡：标题 + 主值 + 可选副标题。
export default function Card(props: { title: string; value: JSX.Element; hint?: string }) {
  return (
    <div class="card">
      <div class="card-title">{props.title}</div>
      <div class="card-value">{props.value}</div>
      {props.hint ? <div class="card-hint">{props.hint}</div> : null}
    </div>
  );
}
