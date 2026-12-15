/** 订阅创建表单的纯逻辑：来源类型、单节点 URI 识别与提交类型判定（不依赖 DOM/网络）。 */

export type ProfileSource = "remote" | "manual";
export type ProfileFormMode = "create" | "edit";

/** 后端 subconv 支持的节点 URI scheme（用于新建表单自动判定为手动导入）。 */
export const NODE_URI_SCHEMES = ["ss", "vless", "vmess", "trojan", "hysteria2", "hy2", "tuic", "socks5", "socks"] as const;

/** 判断字符串是否为受支持的节点 URI（忽略首尾空白与大小写）。 */
export function isNodeUri(value: string): boolean {
  const match = /^([a-z][a-z0-9+.-]*):\/\//i.exec(value.trim());
  if (!match) return false;
  return (NODE_URI_SCHEMES as readonly string[]).includes(match[1].toLowerCase());
}

export interface ProfileDraft {
  mode: ProfileFormMode;
  source: ProfileSource;
  url: string;
  content: string;
}

export interface ResolvedProfile {
  type: "remote" | "manual";
  url?: string;
  content?: string;
}

export type ProfileResolveError = "profiles.errUrl" | "profiles.errContent" | "profiles.errRemoteUrl";

export type ProfileResolveResult = { ok: true; value: ResolvedProfile } | { ok: false; errorKey: ProfileResolveError };

/**
 * 判定新建/编辑订阅的提交类型：
 * - URL 是节点 URI（vless:// / ss:// / ...）→ manual，content 取 content 或 URL；
 * - 来源选 manual → manual，content 必填；
 * - URL 为空且 content 非空 → manual（自动纠正误选的远程订阅）；
 * - 否则为 remote，仅接受 http(s)://；配置内容被忽略。
 * 编辑模式下 manual 只更新元数据，不提交 content。
 */
export function resolveProfileSubmission(draft: ProfileDraft): ProfileResolveResult {
  const url = draft.url.trim();
  const content = draft.content.trim();
  if (draft.mode === "edit") {
    if (draft.source === "manual") return { ok: true, value: { type: "manual" } };
    if (!url) return { ok: false, errorKey: "profiles.errUrl" };
    if (!/^https?:\/\//i.test(url)) return { ok: false, errorKey: "profiles.errRemoteUrl" };
    return { ok: true, value: { type: "remote", url } };
  }
  if (url && isNodeUri(url)) {
    return { ok: true, value: { type: "manual", content: content || url } };
  }
  if (draft.source === "manual") {
    if (!content) return { ok: false, errorKey: "profiles.errContent" };
    return { ok: true, value: { type: "manual", content } };
  }
  if (!url && content) {
    return { ok: true, value: { type: "manual", content } };
  }
  if (!url) return { ok: false, errorKey: "profiles.errUrl" };
  if (!/^https?:\/\//i.test(url)) return { ok: false, errorKey: "profiles.errRemoteUrl" };
  return { ok: true, value: { type: "remote", url } };
}
