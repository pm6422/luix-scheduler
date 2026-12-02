import path from "path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const BACKEND = "http://localhost:3005";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    port: 3006,
    proxy: {
      "/api": { target: BACKEND, changeOrigin: false },
      "/open-api": { target: BACKEND, changeOrigin: false },
      "/oauth2": { target: BACKEND, changeOrigin: false },
      "/login": { target: BACKEND, changeOrigin: false },
      "/logout": { target: BACKEND, changeOrigin: false },
    },
  },
});
