import { describe, expect, it } from "vitest";
import { isNodeUri, resolveProfileSubmission, type ProfileDraft } from "./profile-utils";

const draft = (patch: Partial<ProfileDraft>): ProfileDraft => ({ mode: "create", source: "remote", url: "", content: "", ...patch });

describe("isNodeUri", () => {
  it("识别受支持的节点 URI scheme", () => {
    for (const uri of [
      "vless://00000000-0000-0000-0000-000000000000@node.example.com:443#demo",
      "ss://YWVzLTEyOC1nY206cGFzcw==@node.example.com:443#demo",
      "vmess://eyJ2IjoiMiJ9",
      "trojan://pass@node.example.com:443",
      "hysteria2://pass@node.example.com:443",
      "hy2://pass@node.example.com:443",
      "tuic://uuid:pass@node.example.com:443",
      "socks5://user:pass@127.0.0.1:1080",
      "SOCKS://127.0.0.1:1080",
    ]) expect(isNodeUri(uri), uri).toBe(true);
    expect(isNodeUri("https://example.com/sub/mock")).toBe(false);
    expect(isNodeUri("vmess://")).toBe(true);
    expect(isNodeUri("not-a-uri")).toBe(false);
    expect(isNodeUri("")).toBe(false);
    expect(isNodeUri("hysteria://x")).toBe(false);
  });
});

describe("resolveProfileSubmission", () => {
  it("URL 为节点 URI 时按 manual 提交（content 为空则取 URL）", () => {
    const uri = "vless://00000000-0000-0000-0000-000000000000@node.example.com:443#demo";
    expect(resolveProfileSubmission(draft({ url: uri }))).toEqual({ ok: true, value: { type: "manual", content: uri } });
    expect(resolveProfileSubmission(draft({ url: uri, content: "ss://abc@node.example.com:443" }))).toEqual({
      ok: true,
      value: { type: "manual", content: "ss://abc@node.example.com:443" },
    });
  });

  it("手动来源或 URL 为空且内容非空时按 manual 提交", () => {
    expect(resolveProfileSubmission(draft({ source: "manual", content: "vless://demo" }))).toEqual({
      ok: true,
      value: { type: "manual", content: "vless://demo" },
    });
    expect(resolveProfileSubmission(draft({ source: "remote", content: "proxies:\n  - name: a" }))).toEqual({
      ok: true,
      value: { type: "manual", content: "proxies:\n  - name: a" },
    });
  });

  it("远程 URL 按 remote 提交；非 http(s) 给出清晰错误", () => {
    expect(resolveProfileSubmission(draft({ url: "https://example.com/sub/mock" }))).toEqual({
      ok: true,
      value: { type: "remote", url: "https://example.com/sub/mock" },
    });
    expect(resolveProfileSubmission(draft({ url: "ftp://example.com/sub" }))).toEqual({
      ok: false,
      errorKey: "profiles.errRemoteUrl",
    });
    expect(resolveProfileSubmission(draft({ source: "remote" }))).toEqual({ ok: false, errorKey: "profiles.errUrl" });
    expect(resolveProfileSubmission(draft({ source: "manual" }))).toEqual({ ok: false, errorKey: "profiles.errContent" });
  });

  it("编辑模式只更新元数据，不提交 content", () => {
    expect(resolveProfileSubmission(draft({ mode: "edit", source: "manual" }))).toEqual({ ok: true, value: { type: "manual" } });
    expect(resolveProfileSubmission(draft({ mode: "edit", source: "remote", url: "https://example.com/sub" }))).toEqual({
      ok: true,
      value: { type: "remote", url: "https://example.com/sub" },
    });
  });
});
