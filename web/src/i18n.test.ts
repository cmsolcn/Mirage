import { describe, expect, it } from "vitest";
import { dictKeys, locale, setLocale, t } from "./i18n";

describe("i18n", () => {
  it("zh/en 字典 key 完全对齐", () => {
    expect(dictKeys("en")).toEqual(dictKeys("zh"));
  });

  it("缺省回退中文并支持占位符", () => {
    setLocale("zh");
    expect(t("connections.count", { n: 3 })).toBe("3 条");
    setLocale("en");
    expect(t("connections.count", { n: 3 })).toBe("3 total");
    expect(t("missing.key")).toBe("missing.key");
  });

  it("切换 locale 影响翻译", () => {
    setLocale("en");
    expect(locale()).toBe("en");
    expect(t("tab.overview")).toBe("Overview");
    setLocale("zh");
    expect(t("tab.overview")).toBe("总览");
  });
});
