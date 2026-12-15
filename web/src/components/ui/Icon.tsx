import type { JSX } from "solid-js";

/** 内联 SVG 图标集（无图标字体/运行时依赖）。stroke 风格，24×24 视口。 */
export type IconName =
  | "overview" | "connections" | "traffic" | "proxies" | "rules" | "logs" | "config"
  | "sun" | "moon" | "globe" | "logout" | "search" | "refresh" | "close" | "play" | "pause"
  | "up" | "down" | "cpu" | "memory" | "clock" | "shield" | "check" | "alert" | "link"
  | "gauge" | "server" | "external" | "trash" | "chevron" | "terminal" | "plus" | "device"
  | "info" | "chevron-down" | "arrow-up-right" | "filter" | "copy" | "lock" | "users" | "key"
  | "monitor" | "save" | "diff" | "login" | "download" | "upload" | "cloud" | "edit" | "settings" | "star" | "layers" | "menu";

// 注意：每个图标必须是「工厂函数」而不是静态 JSX 节点。静态 JSX 在模块加载时只创建一份 DOM，
// 同一图标出现在多处（如头部 tab 与页面卡片/设置页）时，Solid 会把同一节点搬到后挂载的位置，
// 导致先挂载处图标消失（2026-12-15 真实浏览器测试发现）。
const PATHS: Record<IconName, () => JSX.Element> = {
  overview: () => <><rect x="3" y="3" width="7" height="9" rx="1.5" /><rect x="14" y="3" width="7" height="5" rx="1.5" /><rect x="14" y="12" width="7" height="9" rx="1.5" /><rect x="3" y="16" width="7" height="5" rx="1.5" /></>,
  connections: () => <><circle cx="5" cy="12" r="2.2" /><circle cx="19" cy="5" r="2.2" /><circle cx="19" cy="19" r="2.2" /><path d="M7.2 11.2 16.8 5.9M7.2 12.8l9.6 5.3" /></>,
  traffic: () => <><path d="M3 17l5-5 4 3 6-7 3 3" /><path d="M3 21h18" /></>,
  proxies: () => <><path d="M12 3v6" /><circle cx="12" cy="12" r="3" /><path d="m5 21 3.5-6M19 21l-3.5-6" /></>,
  rules: () => <><path d="M4 6h16M4 12h10M4 18h7" /><path d="m17 15 4 4M21 15l-4 4" /></>,
  logs: () => <><rect x="4" y="3" width="16" height="18" rx="2" /><path d="M8 8h8M8 12h8M8 16h5" /></>,
  config: () => <><path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3" /><path d="M1 14h6M9 8h6M17 16h6" /></>,
  sun: () => <><circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" /></>,
  moon: () => <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z" />,
  globe: () => <><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3a15 15 0 0 1 0 18a15 15 0 0 1 0-18Z" /></>,
  logout: () => <><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" /><path d="m16 17 5-5-5-5M21 12H9" /></>,
  search: () => <><circle cx="11" cy="11" r="7" /><path d="m21 21-4.3-4.3" /></>,
  refresh: () => <><path d="M21 12a9 9 0 0 1-15.5 6.2L3 16" /><path d="M3 12a9 9 0 0 1 15.5-6.2L21 8" /><path d="M3 21v-5h5M21 3v5h-5" /></>,
  close: () => <path d="M18 6 6 18M6 6l12 12" />,
  play: () => <path d="m7 4 13 8-13 8V4Z" />,
  pause: () => <><path d="M8 5v14M16 5v14" /></>,
  up: () => <path d="M12 19V5M6 11l6-6 6 6" />,
  down: () => <path d="M12 5v14M6 13l6 6 6-6" />,
  cpu: () => <><rect x="6" y="6" width="12" height="12" rx="2" /><path d="M9 9h6v6H9zM9 2v4M15 2v4M9 18v4M15 18v4M2 9h4M2 15h4M18 9h4M18 15h4" /></>,
  memory: () => <><rect x="3" y="7" width="18" height="10" rx="2" /><path d="M7 11v2M11 11v2M15 11v2M19 11v2M7 17v2M12 17v2M17 17v2" /></>,
  clock: () => <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
  shield: () => <><path d="M12 3 5 6v5c0 4.4 3 8 7 10 4-2 7-5.6 7-10V6l-7-3Z" /><path d="m9 12 2 2 4-4" /></>,
  check: () => <path d="m5 12 5 5L20 7" />,
  alert: () => <><path d="M12 4 3 20h18L12 4Z" /><path d="M12 10v4M12 17v.5" /></>,
  link: () => <><path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1.5 1.5" /><path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1.5-1.5" /></>,
  gauge: () => <><path d="M3 13a9 9 0 1 1 18 0" /><path d="m12 13 4-4" /><path d="M12 21h.01" /></>,
  server: () => <><rect x="3" y="4" width="18" height="6" rx="2" /><rect x="3" y="14" width="18" height="6" rx="2" /><path d="M7 7h.01M7 17h.01" /></>,
  external: () => <><path d="M14 3h7v7" /><path d="M10 14 21 3" /><path d="M21 14v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5" /></>,
  trash: () => <><path d="M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14" /></>,
  chevron: () => <path d="m9 6 6 6-6 6" />,
  terminal: () => <><path d="m4 7 5 5-5 5" /><path d="M12 17h8" /></>,
  plus: () => <path d="M12 5v14M5 12h14" />,
  device: () => <><rect x="4" y="4" width="16" height="12" rx="2" /><path d="M8 20h8" /></>,
  monitor: () => <><rect x="2" y="4" width="20" height="13" rx="2" /><path d="M8 21h8M12 17v4" /></>,
  save: () => <><path d="M5 3h11l3 3v15H5V3Z" /><path d="M8 3v6h7V3M8 21v-7h8v7" /></>,
  diff: () => <><rect x="3" y="3" width="7" height="7" rx="1.5" /><rect x="14" y="14" width="7" height="7" rx="1.5" /><path d="M10 6.5h4.5A3.5 3.5 0 0 1 18 10v4M14 17.5h-4.5A3.5 3.5 0 0 1 6 14v-4" /></>,
  download: () => <><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><path d="m7 10 5 5 5-5M12 15V3" /></>,
  upload: () => <><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><path d="m17 8-5-5-5 5M12 3v12" /></>,
  cloud: () => <path d="M17.5 19a4.5 4.5 0 0 0 .5-8.96A6 6 0 0 0 6.2 9.2 4 4 0 0 0 7 19h10.5Z" />,
  edit: () => <><path d="M12 20h9" /><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" /></>,
  settings: () => <><circle cx="12" cy="12" r="3" /><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" /></>,
  login: () => <><path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4" /><path d="m10 17 5-5-5-5M15 12H3" /></>,
  info: () => <><circle cx="12" cy="12" r="9" /><path d="M12 11v5M12 8v.5" /></>,
  "chevron-down": () => <path d="m6 9 6 6 6-6" />,
  "arrow-up-right": () => <><path d="M7 17 17 7" /><path d="M8 7h9v9" /></>,
  filter: () => <><path d="M4 5h16l-6.5 8v5.5L10 21v-8L4 5Z" /></>,
  copy: () => <><rect x="9" y="9" width="11" height="11" rx="2" /><path d="M5 15V6a2 2 0 0 1 2-2h9" /></>,
  lock: () => <><rect x="4" y="10" width="16" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3" /></>,
  users: () => <><circle cx="9" cy="8" r="3.2" /><path d="M3 20a6 6 0 0 1 12 0" /><circle cx="17" cy="9" r="2.6" /><path d="M15.5 20a4.5 4.5 0 0 1 6.5-4" /></>,
  key: () => <><circle cx="8" cy="15" r="4" /><path d="m11 12 8-8M16 4l3 3M14 6l3 3" /></>,
  star: () => <path d="m12 3 2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1L3.2 9.5l6.1-.9L12 3Z" />,
  layers: () => <><path d="m12 3 9 5-9 5-9-5 9-5Z" /><path d="m3 12 9 5 9-5M3 16l9 5 9-5" /></>,
  menu: () => <path d="M4 7h16M4 12h16M4 17h16" />,
};

export default function Icon(props: { name: IconName; size?: number; class?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={props.size ?? 16}
      height={props.size ?? 16}
      fill="none"
      stroke="currentColor"
      stroke-width="1.8"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
      class={props.class}
    >
      {PATHS[props.name]?.()}
    </svg>
  );
}
