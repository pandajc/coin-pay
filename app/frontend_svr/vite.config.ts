import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// dev 端口 8088 与生产 nginx 一致（api_svr CORS 白名单含 localhost:8088）
// /api 反代到本机 api_svr，开发期同源免 CORS；生产由 nginx 同样反代（见 nginx.conf）
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 8088,
    strictPort: true,
    host: true,
    proxy: {
      "/api": {
        target: process.env.VITE_API_PROXY ?? "http://127.0.0.1:8081",
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: "dist",
  },
});
