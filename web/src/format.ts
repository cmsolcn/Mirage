// 面板展示格式化：时间/流量单位/规则中文名（P1）。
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

export function ruleZh(rule: string, payload?: string): string {
  const name = RULE_ZH[rule] ?? rule;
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

const TIME_FMT = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai",
  hour12: false,
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});

/** 绝对时间（Asia/Shanghai）。 */
export function fmtTime(iso: string | number | Date): string {
  if (!iso) return "-";
  const d = iso instanceof Date ? iso : new Date(iso);
  if (Number.isNaN(d.getTime())) return "-";
  const parts = TIME_FMT.formatToParts(d).map((p) => p.value);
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
