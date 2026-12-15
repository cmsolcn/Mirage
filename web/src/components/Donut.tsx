import { createSignal, For, Show } from "solid-js";
import type { JSX } from "solid-js";
import { t } from "../i18n";

export interface DonutSegment {
  label: string;
  value: number;
  color: string;
}

/** 极坐标转直角坐标（角度制，0° 向右，-90° 向上）。 */
function polar(cx: number, cy: number, radius: number, deg: number): [number, number] {
  const rad = (deg * Math.PI) / 180;
  return [cx + radius * Math.cos(rad), cy + radius * Math.sin(rad)];
}

function arcPath(cx: number, cy: number, radius: number, start: number, end: number): string {
  const [sx, sy] = polar(cx, cy, radius, start);
  const [ex, ey] = polar(cx, cy, radius, end);
  const large = end - start > 180 ? 1 : 0;
  return `M ${sx.toFixed(2)} ${sy.toFixed(2)} A ${radius} ${radius} 0 ${large} 1 ${ex.toFixed(2)} ${ey.toFixed(2)}`;
}

/** 精致环形图（Kumo 风格）：分段留缝 + 圆角端帽、中心值、带色点/数值/占比的图例；
 *  hover/focus 高亮对应分段并联动中心值，点击图例可隔离该分段（再点恢复）。 */
export default function Donut(props: {
  segments: DonutSegment[];
  size?: number;
  thickness?: number;
  centerValue?: JSX.Element;
  centerLabel?: string;
}) {
  const [hover, setHover] = createSignal<number | null>(null);
  const [pinned, setPinned] = createSignal<number | null>(null);

  const size = () => props.size ?? 136;
  const thickness = () => props.thickness ?? 12;
  const radius = () => (size() - thickness()) / 2;
  const center = () => size() / 2;
  const total = () => props.segments.reduce((sum, segment) => sum + Math.max(0, segment.value), 0);
  const percent = (value: number) => (total() > 0 ? Math.round((value / total()) * 100) : 0);
  const active = () => hover() ?? pinned();
  const activeSegment = () => {
    const index = active();
    return index === null ? null : props.segments[index] ?? null;
  };
  const visible = () => props.segments.map((segment, index) => ({ segment, index })).filter((item) => item.segment.value > 0);

  interface Arc {
    index: number;
    segment: DonutSegment;
    d: string;
    cap: "round" | "butt";
    full: boolean;
  }

  const arcs = (): Arc[] => {
    const list = visible();
    if (list.length === 0 || total() <= 0) return [];
    const r = radius();
    const c = center();
    const capAngle = ((thickness() / 2 / r) * 180) / Math.PI * 0.85;
    const gap = 3.2;
    let cursor = -90;
    const out: Arc[] = [];
    for (const item of list) {
      const raw = (item.segment.value / total()) * 360;
      if (raw >= 359.5) {
        out.push({ index: item.index, segment: item.segment, d: "", cap: "round", full: true });
        cursor += raw;
        continue;
      }
      const start = cursor + gap / 2;
      const end = cursor + raw - gap / 2;
      const usable = end - start;
      if (usable < 5) {
        const s = cursor + Math.max(0.6, raw * 0.18);
        const e = cursor + raw - Math.max(0.6, raw * 0.18);
        if (e > s) out.push({ index: item.index, segment: item.segment, d: arcPath(c, c, r, s, e), cap: "butt", full: false });
      } else {
        const cap = Math.min(capAngle, usable * 0.22);
        const useCap = cap > 0.3;
        out.push({
          index: item.index,
          segment: item.segment,
          d: arcPath(c, c, r, start + (useCap ? cap : 0), end - (useCap ? cap : 0)),
          cap: useCap ? "round" : "butt",
          full: false,
        });
      }
      cursor += raw;
    }
    return out;
  };

  const pick = (index: number | null) => {
    if (index === null) return;
    setPinned(pinned() === index ? null : index);
  };

  const summary = () =>
    props.segments
      .filter((segment) => segment.value > 0)
      .map((segment) => `${segment.label} ${segment.value} (${percent(segment.value)}%)`)
      .join(", ");

  const centerMain = () => {
    const segment = activeSegment();
    if (segment) return segment.value;
    return props.centerValue ?? total();
  };
  const centerSub = () => {
    const segment = activeSegment();
    if (segment) return `${segment.label} · ${percent(segment.value)}%`;
    return props.centerLabel ?? "";
  };

  return (
    <div class="donut-flex">
      <div class="donut-visual" style={`--donut-size: ${size()}px`}>
        <svg
          width={size()}
          height={size()}
          viewBox={`0 0 ${size()} ${size()}`}
          role="img"
          aria-label={`${t("chart.share")}: ${summary() || t("common.loading")}`}
        >
          <circle
            cx={center()}
            cy={center()}
            r={radius()}
            fill="none"
            stroke="var(--surface-recessed)"
            stroke-width={thickness()}
          />
          <For each={arcs()}>
            {(arc) => {
              const dim = () => active() !== null && active() !== arc.index;
              const common = {
                fill: "none",
                stroke: arc.segment.color,
                "stroke-width": thickness(),
                "stroke-linecap": arc.cap,
                style: `opacity: ${dim() ? 0.28 : 1}; transition: opacity 140ms ease;`,
                class: "donut-arc",
                onMouseEnter: () => setHover(arc.index),
                onMouseLeave: () => setHover(null),
                onClick: () => pick(arc.index),
              };
              return (
                <Show
                  when={!arc.full}
                  fallback={<circle cx={center()} cy={center()} r={radius()} {...common} />}
                >
                  <path d={arc.d} {...common} />
                </Show>
              );
            }}
          </For>
        </svg>
        <div class="donut-center" aria-hidden="true">
          <div class="donut-center-value">{centerMain()}</div>
          <Show when={centerSub()}>
            <div class="donut-center-label">{centerSub()}</div>
          </Show>
        </div>
      </div>
      <div class="donut-legend">
        <For each={props.segments}>
          {(segment, index) => {
            const isActive = () => active() === index();
            const isDim = () => active() !== null && active() !== index();
            const zero = () => segment.value <= 0;
            return (
              <button
                type="button"
                class="donut-row"
                classList={{ active: isActive(), dim: isDim(), zero: zero() }}
                aria-pressed={pinned() === index()}
                title={`${segment.label}: ${segment.value} (${percent(segment.value)}%)`}
                onClick={() => pick(index())}
                onMouseEnter={() => setHover(index())}
                onMouseLeave={() => setHover(null)}
                onFocus={() => setHover(index())}
                onBlur={() => setHover(null)}
              >
                <i class="legend-swatch" style={`--swatch: ${segment.color}`} />
                <span class="donut-row-label">{segment.label}</span>
                <span class="donut-row-value">{segment.value}</span>
                <span class="donut-row-pct">{percent(segment.value)}%</span>
              </button>
            );
          }}
        </For>
      </div>
    </div>
  );
}
