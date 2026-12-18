import { defineConfig, loadEnv } from "vite";
import vue from "@vitejs/plugin-vue";

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  return {
    plugins: [vue()],
    server: {
      host: "0.0.0.0",
      port: 5173,
      proxy: {
        "/api": env.VITE_API_PROXY_TARGET || "http://localhost:8080",
        "/healthz": env.VITE_API_PROXY_TARGET || "http://localhost:8080",
      },
    },
  };
});
