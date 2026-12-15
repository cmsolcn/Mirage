// 面板 API 客户端（P1 只读 + P2 交互；P3 配置下发后续扩展）。

/** ProfileSummary 是订阅档案列表项（P9）。 */
/** ProfileUsage 是订阅流量/到期信息（解析自 Subscription-Userinfo 响应头）。 */
export interface ProfileUsage {
  upload: number;
  download: number;
  total: number;
  expire: number;
}

export interface ProfileSummary {
  id: string;
  name: string;
  type: "remote" | "manual";
  url?: string;
  user_agent?: string;
  interval_hours: number;
  updated_at?: string;
  created_at: string;
  last_error?: string;
  node_count: number;
  sub_path: string;
  usage?: ProfileUsage;
}

export interface ProfileNode {
  name: string;
  type: string;
}

export interface ProfileDetail extends ProfileSummary {
  nodes: ProfileNode[];
}

export interface ProfileInput {
  name: string;
  type: "remote" | "manual";
  url?: string;
  user_agent?: string;
  interval_hours?: number;
  content?: string;
}

export interface AddNodesResult {
  added: number;
  replaced: number;
  node_count: number;
}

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

export interface MemoryPoint {
  t: number;
  inuse: number;
  limit: number;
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
  /** 分组可选成员名（来自内核 /proxies 的 all；仅分组）。 */
  all?: string[];
}

export interface Rule {
  index: number;
  type: string;
  payload: string;
  proxy: string;
  disabled?: boolean;
  hit_count: number;
  hit_at?: string;
  miss_count: number;
  miss_at?: string;
}

/** 规则 provider（rule-set 集合）。 */
export interface RuleProvider {
  name: string;
  type: string;
  vehicle_type?: string;
  behavior?: string;
  format?: string;
  rule_count: number;
  updated_at?: string;
}

/** 可在线修改的内核运行配置（PATCH /configs，不落盘）。 */
export interface RuntimeConfig {
  mode?: string;
  "log-level"?: string;
  "mixed-port"?: number;
  "allow-lan"?: boolean;
  ipv6?: boolean;
  "bind-address"?: string;
  "interface-name"?: string;
  "tcp-concurrent"?: boolean;
  "unified-delay"?: boolean;
  "find-process-mode"?: string;
  "routing-mark"?: number;
  tun?: { enable: boolean };
}

export interface LogEntry {
  time: string;
  level: string;
  message: string;
}

export interface Provider {
  name: string;
  type: string;
  vehicle_type: string;
  updated_at?: string;
  proxy_count: number;
}

export interface ProviderProxy {
  name: string;
  type?: string;
  alive: boolean;
  delay?: number;
  history?: { time: string; delay: number }[];
}

export interface ProviderDetail {
  name: string;
  type?: string;
  vehicle_type?: string;
  test_url?: string;
  updated_at?: string;
  proxies: ProviderProxy[];
}

export interface ApplyProgress {
  stage: string;
  finished: boolean;
  started_at?: string;
  error?: string;
}

export interface DelayResult {
  delay: number;
  error?: string;
}

/** 通用请求：非 2xx 抛出带后端 error 信息的异常。 */
/** ApiError 携带 HTTP 状态码，便于区分 401（需要登录）与其他错误。 */
export class ApiError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
    this.name = "ApiError";
  }
}

let csrfToken = "";

/** setCSRFToken 由鉴权流程在登录/会话恢复后调用；非 GET 请求自动携带。 */
export function setCSRFToken(token: string): void {
  csrfToken = token;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { accept: "application/json" };
  const init: RequestInit = { method, headers, credentials: "same-origin" };
  if (method !== "GET" && method !== "HEAD" && csrfToken) {
    headers["x-csrf-token"] = csrfToken;
  }
  if (body !== undefined) {
    headers["content-type"] = "application/json";
    init.body = JSON.stringify(body);
  }
  const res = await fetch(path, init);
  if (!res.ok) {
    let detail = "";
    try {
      const payload = (await res.json()) as { error?: string };
      detail = payload.error ?? "";
    } catch {
      /* 忽略非 JSON 错误体 */
    }
    throw new ApiError(res.status, `HTTP ${res.status}${detail ? `: ${detail}` : ""}`);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const getJSON = <T>(path: string) => request<T>("GET", path);

/** Xray 按 inbound/outbound/user 标签聚合的流量（P4.2）。 */
export interface TagStat {
  kind: string;
  tag: string;
  up: number;
  down: number;
}

/** 面板自身构建/运行信息（设置页「关于」）。 */
export interface PanelInfo {
  version: string;
  commit: string;
  started_at: string;
  auth_enabled: boolean;
  totp_enabled: boolean;
}

export interface DNSAnswer {
  name: string;
  type: string;
  ttl: number;
  data: string;
}

export interface DNSResult {
  name: string;
  type: string;
  rcode: string;
  status: number;
  answers: DNSAnswer[];
}

/** O1：同步器状态快照（state.json 安全子集）。 */
export interface SyncSnapshot {
  last_attempt_at?: string;
  last_success_at?: string;
  last_result?: string;
  last_error?: string;
  last_config_sha256?: string;
  last_good_sha256?: string;
  reload_pending: boolean;
  proxy_count: number;
  http_status?: number;
  profile_update_interval_hours?: number;
  controller_address?: string;
  controller_version?: string;
  mihomo_binary?: string;
  validate_ok: boolean;
}

/** O1：面板内手动触发一次同步的结果（退出码语义与 CLI 一致）。 */
export interface SyncLastRun {
  exit_code: number;
  output?: string;
  duration_ms: number;
  at: string;
  error?: string;
}

/** O1：GET /api/v1/sync 响应。 */
export interface SyncReport {
  available: boolean;
  state_dir?: string;
  can_run: boolean;
  running: boolean;
  state?: SyncSnapshot;
  last_run?: SyncLastRun;
  error?: string;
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
  providers: async () => (await getJSON<{ providers: Provider[] }>("/api/v1/providers")).providers,
  providerDetail: (name: string) =>
    getJSON<ProviderDetail>(`/api/v1/providers/${encodeURIComponent(name)}`),
  xrayTags: async () => (await getJSON<{ tags: TagStat[] }>("/api/v1/xray/tags")).tags,

  // P2 交互操作（均为内核运行态，不改动 live 配置）。
  closeConnection: (id: string) => request<void>("DELETE", `/api/v1/connections/${encodeURIComponent(id)}`),
  closeAllConnections: () => request<void>("DELETE", "/api/v1/connections"),
  selectProxy: (group: string, name: string) =>
    request<void>("PUT", `/api/v1/proxies/${encodeURIComponent(group)}`, { name }),
  testDelay: (name: string, timeoutMs = 5000) =>
    getJSON<DelayResult>(`/api/v1/proxies/${encodeURIComponent(name)}/delay?timeout=${timeoutMs}`),
  updateProvider: (name: string) => request<void>("PUT", `/api/v1/providers/${encodeURIComponent(name)}`),
  healthcheckProvider: (name: string) =>
    request<void>("GET", `/api/v1/providers/${encodeURIComponent(name)}/healthcheck`),
  setRuleDisabled: (index: number, disabled: boolean) =>
    request<void>("PATCH", "/api/v1/rules/disable", { [String(index)]: disabled }),
  setRulesDisabled: (patch: Record<string, boolean>) => request<void>("PATCH", "/api/v1/rules/disable", patch),
  setLogLevel: (level: string) => request<void>("PATCH", "/api/v1/configs", { "log-level": level }),

  // P8.6 运行配置、分组测速、规则 provider 与缓存运维（运行态，不写 live）。
  runtimeConfig: async () => (await getJSON<{ config: RuntimeConfig }>("/api/v1/configs/runtime")).config,
  patchRuntime: (patch: Partial<RuntimeConfig>) => request<void>("PATCH", "/api/v1/configs/runtime", patch),
  groupDelay: async (group: string, timeoutMs = 5000) =>
    (await getJSON<{ delays: Record<string, number> }>(
      `/api/v1/groups/${encodeURIComponent(group)}/delay?timeout=${timeoutMs}`,
    )).delays,
  ruleProviders: async () =>
    (await getJSON<{ providers: RuleProvider[] }>("/api/v1/rule-providers")).providers,
  updateRuleProvider: (name: string) =>
    request<void>("PUT", `/api/v1/rule-providers/${encodeURIComponent(name)}`),
  flushFakeIP: () => request<void>("POST", "/api/v1/cache/fakeip/flush"),
  flushDNSCache: () => request<void>("POST", "/api/v1/cache/dns/flush"),

  // P3 配置编辑：校验/差异/安全下发/审计（design D15）。
  editConfig: () => getJSON<ConfigSnapshot>("/api/v1/config/edit"),
  validateConfig: (content: string) => request<{ valid: boolean }>("POST", "/api/v1/config/validate", { content }),
  diffConfig: (content: string) =>
    request<{ diff: ConfigDiff }>("POST", "/api/v1/config/diff", { content }).then((r) => r.diff),
  applyProgress: () => getJSON<ApplyProgress>("/api/v1/config/apply/progress"),
  applyConfig: (content: string) =>
    request<ConfigApplyResult>("POST", "/api/v1/config/apply", { content, actor: "local" }),

  // P9 订阅档案与节点导入/导出（内置订阅链接；不直接写 live）。
  // P12 备份与恢复（订阅档案整包）。
  exportBackupURL: "/api/v1/backup/export",
  importBackup: (mode: "merge" | "replace", bundle: unknown) =>
    request<{ imported: number; skipped: number; skipped_names?: string[] }>(
      "POST",
      `/api/v1/backup/import?mode=${mode}`,
      bundle,
    ),
  // P9 订阅档案
  profiles: async () => (await getJSON<{ profiles: ProfileSummary[] }>("/api/v1/profiles")).profiles,
  profile: (id: string) => getJSON<ProfileDetail>(`/api/v1/profiles/${encodeURIComponent(id)}`),
  createProfile: (input: ProfileInput) => request<ProfileDetail>("POST", "/api/v1/profiles", input),
  updateProfile: (id: string, input: Partial<ProfileInput>) =>
    request<ProfileDetail>("PATCH", `/api/v1/profiles/${encodeURIComponent(id)}`, input),
  deleteProfile: (id: string) => request<void>("DELETE", `/api/v1/profiles/${encodeURIComponent(id)}`),
  refreshProfile: (id: string) => request<ProfileDetail>("POST", `/api/v1/profiles/${encodeURIComponent(id)}/refresh`),
  addProfileNodes: (id: string, yaml: string, replace: boolean) =>
    request<AddNodesResult>("POST", `/api/v1/profiles/${encodeURIComponent(id)}/nodes`, { yaml, replace }),
  removeProfileNode: (id: string, name: string) =>
    request<ProfileDetail>("DELETE", `/api/v1/profiles/${encodeURIComponent(id)}/nodes/${encodeURIComponent(name)}`),
  profileExportURL: (id: string, format: "yaml" | "json") =>
    `/api/v1/profiles/${encodeURIComponent(id)}/nodes/export?format=${format}`,
  profileSubscriptionURL: (id: string) => `/api/v1/profiles/${encodeURIComponent(id)}/subscription`,
  // O4：订阅复制、全局节点导出与写操作审计。
  duplicateProfile: (id: string) =>
    request<ProfileDetail>("POST", `/api/v1/profiles/${encodeURIComponent(id)}/duplicate`),
  profilesExportAllURL: (format: "yaml" | "json") => `/api/v1/profiles/export?format=${format}`,
  auditActions: async (limit = 50) => {
    const data = await getJSON<{ actions: AuditAction[] | null }>(`/api/v1/audit/actions?limit=${limit}`);
    return data.actions ?? [];
  },

  panelInfo: () => getJSON<PanelInfo>("/api/v1/panel"),
  syncStatus: () => getJSON<SyncReport>("/api/v1/sync"),
  runSync: () => request<{ result: SyncLastRun; status: SyncReport }>("POST", "/api/v1/sync/run"),
  dnsQuery: (name: string, type: string) =>
    getJSON<DNSResult>(`/api/v1/dns/query?name=${encodeURIComponent(name)}&type=${encodeURIComponent(type)}`),
  configHistory: (limit = 20) =>
    getJSON<{ history: AuditEntry[] }>(`/api/v1/config/history?limit=${limit}`).then((r) => r.history),
};

export type EventName = "traffic" | "memory" | "connections" | "log";

/** AuthSession 是 /api/v1/auth/session 与登录响应（P6）。 */
export interface AuthSession {
  authenticated: boolean;
  user: string;
  csrf_token: string;
  expires_at: string;
}

/**
 * parseSessionResponse 解析 GET /api/v1/auth/session 的响应（纯函数，便于单测）。
 *
 * - 鉴权启用且已登录：200 + AuthSession JSON → 返回会话；
 * - 鉴权启用但未登录：401 + {error} JSON → 抛出 ApiError(401)，App 据此展示登录页；
 * - 鉴权未启用：路由未注册，SPA 回退返回 200 HTML → 视为匿名、无需登录。
 * 注意：不能「只要 JSON 可解析就当作会话」，否则 401 的 {"error":…} 会被误判为已登录，
 * 导致登录页不出现（P12 引入的回归，2026-12-15 由真实浏览器测试发现）。
 */
export function parseSessionResponse(status: number, ok: boolean, text: string): AuthSession {
  let payload: unknown = null;
  try {
    payload = JSON.parse(text);
  } catch {
    payload = null;
  }
  if (ok) {
    if (payload && typeof payload === "object" && "authenticated" in payload) {
      return payload as AuthSession;
    }
    return { authenticated: false, user: "", csrf_token: "", expires_at: "" };
  }
  const detail =
    payload && typeof payload === "object" && typeof (payload as { error?: unknown }).error === "string"
      ? (payload as { error: string }).error
      : "";
  throw new ApiError(status, `HTTP ${status}${detail ? `: ${detail}` : ""}`);
}

export const authAPI = {
  session: async () => {
    const response = await fetch("/api/v1/auth/session", {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    const text = await response.text();
    const session = parseSessionResponse(response.status, response.ok, text);
    setCSRFToken(session.csrf_token ?? "");
    return session;
  },
  login: async (username: string, password: string, totp = "") => {
    const s = await request<AuthSession>("POST", "/api/v1/auth/login", { username, password, totp });
    setCSRFToken(s.csrf_token);
    return s;
  },
  logout: async () => {
    await request<void>("POST", "/api/v1/auth/logout");
    setCSRFToken("");
  },
};

/** 判断错误是否为"需要登录"（401）。 */
export function isUnauthorized(err: unknown): boolean {
  return err instanceof ApiError && err.status === 401;
}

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

// ---- P3 配置编辑与安全下发 ----

export interface ConfigSnapshot {
  path: string;
  sha256: string;
  content: string;
}

export interface ConfigDiff {
  unified: string;
  added: number;
  removed: number;
}

export interface ConfigApplyResult {
  applied: boolean;
  rolled_back: boolean;
  path: string;
  sha256_before: string;
  sha256_after: string;
  controller_version?: string;
  message: string;
  diff: ConfigDiff;
}

export interface AuditAction {
  time: string;
  actor: string;
  action: string;
  target?: string;
  result: "ok" | "error" | string;
  detail?: string;
}

export interface AuditEntry {
  time: string;
  actor: string;
  action: string;
  result: string;
  sha256_before?: string;
  sha256_after?: string;
  diff_hash?: string;
  message?: string;
}

/** 流量图表用的时间点（t 为 Unix 秒）。 */
export interface TrafficPoint {
  t: number;
  up: number;
  down: number;
}
