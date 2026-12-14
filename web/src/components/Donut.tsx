import type { JSX } from "solid-js";
import { t } from "../i18n";

export interface DonutSegment {
  label: string;
  value: number;
  color: string;
}

/** SVG 环形图（网络类型等占比）。 */
export default function Donut(props: {
  segments: DonutSegment[];
  size?: number;
  thickness?: number;
  centerValue?: JSX.Element;
  centerLabel?: string;
}) {
  const size = () => props.size ?? 118;
  const thickness = () => props.thickness ?? 13;
  const radius = () => (size() - thickness()) / 2;
  const circumference = () => 2 * Math.PI * radius();
  const total = () => props.segments.reduce((sum, segment) => sum + segment.value, 0);
  const visible = () => props.segments.filter((segment) => segment.value > 0);

  let offset = 0;
  const arcs = () => {
    offset = 0;
    return visible().map((segment) => {
      const length = total() > 0 ? (segment.value / total()) * circumference() : 0;
      const dash = `${length} ${circumference() - length}`;
      const rotate = (offset / circumference()) * 360 - 90;
      offset += length;
      return { segment, dash, rotate };
    });
  };

  return (
    <div class="donut-flex">
      <svg width={size()} height={size()} viewBox={`0 0 ${size()} ${size()}`} role="img" aria-label={t("chart.share")}>
        <circle cx={size() / 2} cy={size() / 2} r={radius()} fill="none" stroke="var(--line-hairline)" stroke-width={thickness()} />
        {arcs().map((arc) => (
          <circle
            cx={size() / 2}
            cy={size() / 2}
            r={radius()}
            fill="none"
            stroke={arc.segment.color}
            stroke-width={thickness()}
            stroke-dasharray={arc.dash}
            stroke-linecap="butt"
            transform={`rotate(${arc.rotate} ${size() / 2} ${size() / 2})`}
          />
        ))}
        <text
          x="50%"
          y="47%"
          text-anchor="middle"
          dominant-baseline="middle"
          fill="var(--text-default)"
          font-size="17"
          font-weight="650"
        >
          {props.centerValue ?? total()}
        </text>
        <text x="50%" y="62%" text-anchor="middle" fill="var(--text-muted)" font-size="10.5">
          {props.centerLabel ?? ""}
        </text>
      </svg>
      <div class="donut-legend">
        {props.segments.map((segment) => (
          <div class="row">
            <i class="legend-swatch" style={`--swatch: ${segment.color}`} />
            <span>{segment.label}</span>
            <b>{segment.value}</b>
          </div>
        ))}
      </div>
    </div>
  );
}
