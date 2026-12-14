import { defineConfig } from "vite";
import solid from "vite-plugin-solid";

// 阶段二面板前端构建：产物 dist/ 由 `make web-build` 复制进二进制 embed。
export default defineConfig({
  plugins: [solid()],
  build: {
    target: "es2020",
    outDir: "dist",
    assetsDir: "assets",
    sourcemap: false,
    cssCodeSplit: false,
    reportCompressedSize: true,
  },
});
