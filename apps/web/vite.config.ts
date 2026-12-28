import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const shared = fileURLToPath(new URL("../../packages/shared/src", import.meta.url));

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@classfork/shared": `${shared}/contract.ts` } },
  server: {
    fs: { allow: [".", shared] },
    // The API refuses sockets from another host, so leave changeOrigin off.
    proxy: { "/api": { target: "http://127.0.0.1:3000", ws: true, changeOrigin: false } },
  },
});
