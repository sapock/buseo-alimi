import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// 개발 중에는 `pnpm dev`(5173)가 /api를 Go 서버로 넘긴다. Go 서버 주소는 ALIMI_API로 바꿀 수 있다.
const api = process.env.ALIMI_API ?? "http://localhost:8070";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    // Go가 실행 파일에 넣는 위치(internal/webui/webui.go의 dist/app).
    outDir: "../internal/webui/dist/app",
    emptyOutDir: true,
    sourcemap: false,
  },
  server: {
    proxy: {
      "/api": { target: api, changeOrigin: false },
      "/uploads": { target: api, changeOrigin: false },
    },
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
