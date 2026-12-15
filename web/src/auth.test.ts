import { describe, expect, it } from "vitest";
import { ApiError, isUnauthorized, parseSessionResponse } from "./api";

// 2026-12-15：真实浏览器测试发现，鉴权启用时 /auth/session 的 401 JSON（{error}）曾被
// 当作已登录会话返回，导致登录页不出现。这里锁定三种响应的解析语义。
describe("parseSessionResponse", () => {
  it("200 + AuthSession JSON 返回会话", () => {
    const body = JSON.stringify({
      authenticated: true,
      user: "admin",
      csrf_token: "csrf-token-demo",
      expires_at: "2026-12-15T22:00:00+08:00",
    });
    const session = parseSessionResponse(200, true, body);
    expect(session.user).toBe("admin");
    expect(session.csrf_token).toBe("csrf-token-demo");
  });

  it("未启用鉴权时 200 + SPA HTML 回退视为匿名且无需登录", () => {
    const session = parseSessionResponse(200, true, "<!doctype html><html><body>spa</body></html>");
    expect(session.authenticated).toBe(false);
    expect(session.user).toBe("");
    expect(session.csrf_token).toBe("");
  });

  it("401 + {error} JSON 抛出 401 ApiError（App 据此显示登录页）", () => {
    let caught: unknown;
    try {
      parseSessionResponse(401, false, JSON.stringify({ error: "未登录或会话已过期" }));
    } catch (err) {
      caught = err;
    }
    expect(caught).toBeInstanceOf(ApiError);
    expect((caught as ApiError).status).toBe(401);
    expect((caught as Error).message).toContain("未登录或会话已过期");
    expect(isUnauthorized(caught)).toBe(true);
  });

  it("401 空响应体同样抛出 401 ApiError", () => {
    expect(() => parseSessionResponse(401, false, "")).toThrowError(ApiError);
  });

  it("500 错误不会被视为未登录（避免误跳登录页）", () => {
    let caught: unknown;
    try {
      parseSessionResponse(500, false, JSON.stringify({ error: "internal" }));
    } catch (err) {
      caught = err;
    }
    expect(caught).toBeInstanceOf(ApiError);
    expect((caught as ApiError).status).toBe(500);
    expect(isUnauthorized(caught)).toBe(false);
  });
});
