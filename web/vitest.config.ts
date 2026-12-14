import { defineConfig } from "vitest/config";
import solid from "vite-plugin-solid";

// 单测默认 node 环境（纯逻辑测试；组件测试后续按需切换 jsdom）。
export default defineConfig({
  plugins: [solid()],
  test: {
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
