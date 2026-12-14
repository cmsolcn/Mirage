// 轻量 i18n：无运行时依赖，字典内联，locale 持久化到 localStorage。
import { createSignal } from "solid-js";
import { EXTRA_EN, EXTRA_ZH } from "./i18n-extra";

export type Locale = "zh" | "en";

const STORAGE_KEY = "mirage.locale";

const DICT: Record<Locale, Record<string, string>> = {
  zh: {
    "app.subtitle": "{kind} {version} · 自研面板",
    "app.connecting": "连接中…",
    "tab.overview": "总览",
    "tab.connections": "连接",
    "tab.traffic": "流量",
    "tab.proxies": "代理",
    "tab.rules": "规则",
    "tab.logs": "日志",
    "tab.config": "配置",
    "action.theme": "主题",
    "action.logout": "退出登录",
    "app.loading": "加载中…",
    "login.title": "登录 Mirage 面板",
    "login.subtitle": "面板已启用鉴权，请输入账号继续",
    "login.username": "用户名",
    "login.password": "密码",
    "login.totp": "动态码（如已启用 TOTP）",
    "login.submit": "登录",
    "login.submitting": "登录中…",
    "login.failed": "用户名、密码或动态码错误",
    "login.throttled": "尝试过于频繁，请稍后再试",
    "action.lang": "语言",
    "theme.auto": "跟随系统",
    "theme.light": "浅色",
    "theme.dark": "深色",
    "skip.content": "跳到主要内容",
    "notice.xray":
      "Xray 模式：提供流量/内存统计与配置文件安全下发（xray run -test 校验后重启 xray-core，失败自动回滚）；连接列表、代理/规则受 Xray API 限制，处于降级状态（design §16.6）。",
    "footer.budget": "Mirage 面板 · SSE 单条上游流 · 预算：JS gzip ≤ 120KB / 浏览堆 ≤ 25MB@500 连接",
    "overview.upRate": "上传速率",
    "overview.downRate": "下载速率",
    "overview.upTotal": "上传总量",
    "overview.downTotal": "下载总量",
    "overview.connections": "活动连接",
    "overview.memory": "内存占用",
    "overview.memoryLimit": "上限 {limit}",
    "overview.realtime": "实时流量",
    "overview.realtimeHint": "最近 2 分钟（SSE 1Hz）",
    "overview.tags": "标签流量",
    "overview.tagsHint": "Xray inbound / outbound / user（累计）",
    "overview.tagsKind": "类型",
    "overview.tagsTag": "标签",
    "overview.tagsUp": "上行",
    "overview.tagsDown": "下行",
    "overview.tagsEmpty":
      "暂无标签流量。若长时间为空，请确认 Xray 配置已开启 policy.system.statsInboundUplink/Downlink 与 statsOutboundUplink/Downlink（design §16.6）。",
    "overview.kernelInfo": "内核信息",
    "overview.kernel": "内核",
    "overview.version": "版本",
    "overview.mode": "模式",
    "traffic.legendUp": "上传",
    "traffic.legendDown": "下载",
    "traffic.currentUp": "当前上传",
    "traffic.currentDown": "当前下载",
    "traffic.peakUp": "峰值上传",
    "traffic.peakHint": "最近 2 分钟",
    "traffic.samples": "采样点",
    "traffic.samplesHint": "最多 120 个",
    "traffic.curve": "速率曲线",
    "traffic.curveHint": "上传 / 下载（B/s）",
    "connections.title": "连接",
    "connections.count": "{n} 条",
    "connections.closeAll": "关闭全部",
    "connections.search": "搜索 主机 / 规则 / IP / 进程 / 链路",
    "connections.confirmCloseAll": "确定关闭全部连接？已建立的代理会话会中断。",
    "connections.thTime": "时间",
    "connections.thHost": "主机",
    "connections.thRule": "规则",
    "connections.thChains": "链路",
    "connections.thDest": "来源 → 目标",
    "connections.thTraffic": "↑ / ↓",
    "connections.thActions": "操作",
    "connections.close": "关闭",
    "proxies.groups": "分组",
    "proxies.groupsCount": "{n} 个",
    "proxies.current": "当前：{name}",
    "proxies.nodes": "节点",
    "proxies.nodesCount": "{n} 个",
    "proxies.unavailable": "不可用",
    "proxies.test": "测速",
    "proxies.delayFail": "失败：{err}",
    "proxies.update": "更新",
    "proxies.healthcheck": "健康检查",
    "proxies.provider": "Provider",
    "proxies.providerCount": "{n} 个节点",
    "proxies.updatedAt": "更新于 {time}",
    "rules.title": "规则",
    "rules.count": "{n} 条（临时启停，重启后复位）",
    "rules.enable": "启用",
    "rules.index": "#",
    "rules.type": "类型",
    "rules.policy": "策略",
    "logs.title": "日志",
    "logs.kernelLevel": "内核级别",
    "logs.filter": "过滤",
    "logs.all": "全部",
    "logs.count": "{n} 条",
    "config.title": "配置",
    "config.sub":
      "{path} · sha {sha} · 应用前会做 L1 + mihomo -t 校验，失败自动回滚（仅编辑 live 配置，下次 mirage sync 会按输入重新渲染）",
    "config.subXray":
      "{path} · sha {sha} · 应用前会执行 xray run -test 校验，通过后重启 xray-core；失败自动回滚",
    "config.liveFallback": "live 配置",
    "config.validate": "校验",
    "config.diff": "生成 diff",
    "config.apply": "应用并热重载",
    "config.reset": "恢复",
    "config.validPassed": "校验通过（L1 + mihomo -t）",
    "config.restored": "已恢复为当前 live 内容",
    "config.confirmApply": "应用配置到 live 并热重载？失败会自动回滚。",
    "config.diffTitle": "diff（新增 {added} 行 / 删除 {removed} 行）",
    "config.diffSame": "（内容相同）",
    "config.audit": "下发审计",
    "config.thTime": "时间",
    "config.thActor": "actor",
    "config.thResult": "结果",
    "config.thSha": "sha 变化",
    "config.thMessage": "说明",
    "config.emptyAudit": "暂无下发记录",
    "common.unsupported": "当前视图不可用",
    "common.close": "关闭",
    "common.retry": "重试",
  },
  en: {
    "app.subtitle": "{kind} {version} · self-hosted panel",
    "app.connecting": "connecting…",
    "tab.overview": "Overview",
    "tab.connections": "Connections",
    "tab.traffic": "Traffic",
    "tab.proxies": "Proxies",
    "tab.rules": "Rules",
    "tab.logs": "Logs",
    "tab.config": "Config",
    "action.theme": "Theme",
    "action.logout": "Sign out",
    "app.loading": "loading…",
    "login.title": "Sign in to Mirage",
    "login.subtitle": "Authentication is enabled; sign in to continue",
    "login.username": "Username",
    "login.password": "Password",
    "login.totp": "TOTP code (if enabled)",
    "login.submit": "Sign in",
    "login.submitting": "signing in…",
    "login.failed": "Invalid username, password or TOTP code",
    "login.throttled": "Too many attempts, try again later",
    "action.lang": "Language",
    "theme.auto": "System",
    "theme.light": "Light",
    "theme.dark": "Dark",
    "skip.content": "Skip to content",
    "notice.xray":
      "Xray mode: traffic/memory statistics and safe config apply are available (validated with xray run -test, restart with rollback); connections, proxies and rules stay degraded by the Xray API (design §16.6).",
    "footer.budget": "Mirage panel · single upstream SSE stream · budget: JS gzip ≤ 120KB / heap ≤ 25MB @500 connections",
    "overview.upRate": "Upload rate",
    "overview.downRate": "Download rate",
    "overview.upTotal": "Upload total",
    "overview.downTotal": "Download total",
    "overview.connections": "Active connections",
    "overview.memory": "Memory in use",
    "overview.memoryLimit": "limit {limit}",
    "overview.realtime": "Live traffic",
    "overview.realtimeHint": "last 2 minutes (SSE 1Hz)",
    "overview.tags": "Tag traffic",
    "overview.tagsHint": "Xray inbound / outbound / user (cumulative)",
    "overview.tagsKind": "Kind",
    "overview.tagsTag": "Tag",
    "overview.tagsUp": "Up",
    "overview.tagsDown": "Down",
    "overview.tagsEmpty":
      "No tag traffic yet. If it stays empty, enable policy.system.statsInboundUplink/Downlink and statsOutboundUplink/Downlink in your Xray config (design §16.6).",
    "overview.kernelInfo": "Kernel info",
    "overview.kernel": "Kernel",
    "overview.version": "Version",
    "overview.mode": "Mode",
    "traffic.legendUp": "Up",
    "traffic.legendDown": "Down",
    "traffic.currentUp": "Current upload",
    "traffic.currentDown": "Current download",
    "traffic.peakUp": "Peak upload",
    "traffic.peakHint": "last 2 minutes",
    "traffic.samples": "Samples",
    "traffic.samplesHint": "up to 120 points",
    "traffic.curve": "Rate curve",
    "traffic.curveHint": "upload / download (B/s)",
    "connections.title": "Connections",
    "connections.count": "{n} total",
    "connections.closeAll": "Close all",
    "connections.search": "Search host / rule / IP / process / chain",
    "connections.confirmCloseAll": "Close all connections? Established proxy sessions will be interrupted.",
    "connections.thTime": "Time",
    "connections.thHost": "Host",
    "connections.thRule": "Rule",
    "connections.thChains": "Chain",
    "connections.thDest": "Source → Target",
    "connections.thTraffic": "↑ / ↓",
    "connections.thActions": "Actions",
    "connections.close": "Close",
    "proxies.groups": "Groups",
    "proxies.groupsCount": "{n} total",
    "proxies.current": "Current: {name}",
    "proxies.nodes": "Nodes",
    "proxies.nodesCount": "{n} total",
    "proxies.unavailable": "unavailable",
    "proxies.test": "Test",
    "proxies.delayFail": "failed: {err}",
    "proxies.update": "Update",
    "proxies.healthcheck": "Health check",
    "proxies.provider": "Providers",
    "proxies.providerCount": "{n} nodes",
    "proxies.updatedAt": "updated {time}",
    "rules.title": "Rules",
    "rules.count": "{n} rules (temporary toggle, reset after restart)",
    "rules.enable": "Enable",
    "rules.index": "#",
    "rules.type": "Type",
    "rules.policy": "Policy",
    "logs.title": "Logs",
    "logs.kernelLevel": "Kernel level",
    "logs.filter": "Filter",
    "logs.all": "All",
    "logs.count": "{n} entries",
    "config.title": "Configuration",
    "config.sub":
      "{path} · sha {sha} · validated with L1 + mihomo -t, auto rollback on failure (edits the live config only; the next mirage sync will re-render it)",
    "config.subXray":
      "{path} · sha {sha} · validated with xray run -test, then restart xray-core; auto rollback on failure",
    "config.liveFallback": "live config",
    "config.validate": "Validate",
    "config.diff": "Generate diff",
    "config.apply": "Apply & reload",
    "config.reset": "Reset",
    "config.validPassed": "Validation passed (L1 + mihomo -t)",
    "config.restored": "Restored to the current live content",
    "config.confirmApply": "Apply the config to live and reload? Failure triggers automatic rollback.",
    "config.diffTitle": "diff ({added} added / {removed} removed)",
    "config.diffSame": "(no changes)",
    "config.audit": "Apply audit",
    "config.thTime": "Time",
    "config.thActor": "actor",
    "config.thResult": "Result",
    "config.thSha": "sha change",
    "config.thMessage": "Message",
    "config.emptyAudit": "No apply history yet",
    "common.unsupported": "This view is not available",
    "common.close": "Close",
    "common.retry": "Retry",
  },
};

Object.assign(DICT.zh, EXTRA_ZH);
Object.assign(DICT.en, EXTRA_EN);

function detect(stored: string | null): Locale {
  if (stored === "zh" || stored === "en") return stored;
  if (typeof navigator !== "undefined" && navigator.language.toLowerCase().startsWith("zh")) return "zh";
  return "en";
}

export const [locale, setLocaleSignal] = createSignal<Locale>(
  detect(typeof localStorage !== "undefined" ? localStorage.getItem(STORAGE_KEY) : null),
);

function applyDocumentLang(next: Locale): void {
  if (typeof document !== "undefined") {
    document.documentElement.lang = next === "zh" ? "zh-CN" : "en";
  }
}

export function setLocale(next: Locale): void {
  setLocaleSignal(next);
  applyDocumentLang(next);
  if (typeof localStorage !== "undefined") localStorage.setItem(STORAGE_KEY, next);
}

/** 初始化：同步 <html lang> 与已持久化的 locale。 */
export function initLocale(): void {
  applyDocumentLang(locale());
}

/** t 翻译；支持 {name} 占位符替换。当前 locale 信号未命中时回退中文。 */
export function t(key: string, vars?: Record<string, string | number>): string {
  const dict = DICT[locale()] ?? DICT.zh;
  let text = dict[key] ?? DICT.zh[key] ?? key;
  if (vars) {
    for (const [name, value] of Object.entries(vars)) {
      text = text.split(`{${name}}`).join(String(value));
    }
  }
  return text;
}

/** 供测试使用：导出字典做 key 对齐校验。 */
export function dictKeys(target: Locale): string[] {
  return Object.keys(DICT[target]).sort();
}
