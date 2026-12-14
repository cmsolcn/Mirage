// 面板展示格式化：时间/流量单位/规则名（P1；P5 起支持中英 locale）。
import { locale } from "./i18n";

export const RULE_ZH: Record<string, string> = {
  Match: "匹配（兜底）",
  GeoIP: "GeoIP",
  IPCIDR: "IP 段",
  Domain: "域名",
  DomainSuffix: "域名后缀",
  DomainKeyword: "域名关键字",
  DomainRegex: "域名正则",
  RuleSet: "规则集",
  ProcessName: "进程名",
  ProcessPath: "进程路径",
  SrcIPCIDR: "来源 IP 段",
  DstPort: "目标端口",
  SrcPort: "来源端口",
  Network: "网络类型",
  Inbound: "入站",
  Not: "非",
  And: "且",
  Or: "或",
  SubRule: "子规则",
};

// RULE_EN 仅覆盖需要意译的类型；其余内核类型名保持原样。
const RULE_EN: Record<string, string> = {
  Match: "match (fallback)",
  IPCIDR: "IP CIDR",
  DomainSuffix: "domain suffix",
  DomainKeyword: "domain keyword",
  DomainRegex: "domain regex",
  RuleSet: "rule set",
  ProcessName: "process name",
  ProcessPath: "process path",
  SrcIPCIDR: "source IP CIDR",
  DstPort: "destination port",
  SrcPort: "source port",
  Network: "network",
  Inbound: "inbound",
  Not: "not",
  And: "and",
  Or: "or",
  SubRule: "sub-rule",
};

export function ruleZh(rule: string, payload?: string): string {
  const name = locale() === "zh" ? (RULE_ZH[rule] ?? rule) : (RULE_EN[rule] ?? rule);
  return payload ? `${name} ${payload}` : name;
}

const KB = 1024;
const MB = 1024 * KB;
const GB = 1024 * MB;
const TB = 1024 * GB;

/** 累计流量：始终以 MB/GB/TB 展示（避免小数字节）。 */
export function fmtTotal(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 MB";
  if (bytes >= TB) return `${(bytes / TB).toFixed(2)} TB`;
  if (bytes >= GB) return `${(bytes / GB).toFixed(2)} GB`;
  return `${(bytes / MB).toFixed(2)} MB`;
}

/** 速率：B/s、KB/s、MB/s。 */
export function fmtRate(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B/s";
  if (bytes >= MB) return `${(bytes / MB).toFixed(2)} MB/s`;
  if (bytes >= KB) return `${(bytes / KB).toFixed(1)} KB/s`;
  return `${Math.round(bytes)} B/s`;
}

const TIME_ZONE = "Asia/Shanghai";

function timeFmt(): Intl.DateTimeFormat {
  return new Intl.DateTimeFormat(locale() === "zh" ? "zh-CN" : "en-GB", {
    timeZone: TIME_ZONE,
    hour12: false,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

// fmtClock 表格用的短时间（HH:MM:SS，按当前 locale 与 Asia/Shanghai）。
export function fmtClock(ts: string | number | Date): string {
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return "-";
  return d.toLocaleTimeString(locale() === "zh" ? "zh-CN" : "en-GB", { hour12: false, timeZone: "Asia/Shanghai" });
}

/** 绝对时间（Asia/Shanghai）。 */
export function fmtTime(iso: string | number | Date): string {
  if (!iso) return "-";
  const d = iso instanceof Date ? iso : new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  const parts = timeFmt().formatToParts(d).map((p) => p.value);
  return parts.join("");
}

/** 相对时长（秒 → 中文短格式）。 */
export function fmtAge(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  const sec = Math.max(0, Math.floor((Date.now() - d.getTime()) / 1000));
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m`;
  if (sec < 86400) return `${Math.floor(sec / 3600)}h`;
  return `${Math.floor(sec / 86400)}d`;
}

/** 运行时长（秒 → 2h 34m / 3d 5h），用于状态条。 */
export function fmtUptime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return "-";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${String(minutes).padStart(2, "0")}m`;
  if (minutes > 0) return `${minutes}m`;
  return `${Math.floor(seconds)}s`;
}
