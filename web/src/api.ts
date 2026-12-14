// 面板只读 API 客户端（P1：meta/overview/connections/proxies/rules/logs + SSE）。
export interface Meta {
  kind: string;
  version: string;
  started_at?: string;
}

export interface Overview {
  kind: string;
  version: string;
  mode?: string;
  up: number;
  down: number;
  up_total: number;
  down_total: number;
  connections: number;
  memory_inuse: number;
  memory_limit: number;
}

export interface Traffic {
  up: number;
  down: number;
  up_total: number;
  down_total: number;
}

export interface Connection {
  id: string;
  start: string;
  host?: string;
  sniff_host?: string;
  network?: string;
  type?: string;
  rule?: string;
  rule_payload?: string;
  chains?: string[];
  source_ip?: string;
  source_port?: string;
  destination_ip?: string;
  destination_port?: string;
  process?: string;
  upload: number;
  download: number;
  upload_speed: number;
  download_speed: number;
}

export interface Proxy {
  name: string;
  type: string;
  now?: string;
  alive: boolean;
  delay: number;
  group: boolean;
}

export interface Rule {
  type: string;
  payload: string;
  proxy: string;
}

export interface LogEntry {
  time: string;
  level: string;
  message: string;
}

async function getJSON<T>(path: string): Promise<T> {
  const res = await fetch(path, { headers: { accept: "application/json" } });
  if (!res.ok) {
    let detail = "";
    try {
      const body = (await res.json()) as { error?: string };
      detail = body.error ?? "";
    } catch {
      /* 忽略非 JSON 错误体 */
    }
    throw new Error(`HTTP ${res.status}${detail ? `: ${detail}` : ""}`);
  }
  return (await res.json()) as T;
}

export const api = {
  meta: () => getJSON<Meta>("/api/v1/meta"),
  overview: () => getJSON<Overview>("/api/v1/overview"),
  connections: async () => (await getJSON<{ connections: Connection[] }>("/api/v1/connections")).connections,
  proxies: async () => (await getJSON<{ proxies: Proxy[] }>("/api/v1/proxies")).proxies,
  rules: async () => (await getJSON<{ rules: Rule[] }>("/api/v1/rules")).rules,
  logs: async (level = "", limit = 200) => {
    const q = new URLSearchParams();
    if (level) q.set("level", level);
    q.set("limit", String(limit));
    return (await getJSON<{ logs: LogEntry[] }>(`/api/v1/logs?${q.toString()}`)).logs;
  },
};

export type EventName = "traffic" | "memory" | "connections" | "log";

/** 建立单条 SSE 连接并分发事件；返回关闭函数。 */
export function subscribeEvents(handlers: Partial<Record<EventName, (data: unknown) => void>>): () => void {
  const es = new EventSource("/api/v1/events");
  (Object.keys(handlers) as EventName[]).forEach((name) => {
    const fn = handlers[name];
    if (!fn) return;
    es.addEventListener(name, (ev) => {
      try {
        fn(JSON.parse((ev as MessageEvent).data as string));
      } catch {
        /* 单个坏事件不影响连接 */
      }
    });
  });
  return () => es.close();
}

/** 流量图表用的时间点（t 为 Unix 秒）。 */
export interface TrafficPoint {
  t: number;
  up: number;
  down: number;
}
