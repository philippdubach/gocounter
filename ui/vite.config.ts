import { resolve } from "node:path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig, type Plugin } from "vite"

// main.tsx runs start.tsx only once the texts are there. This lets the browser
// fetch both at the same time.
const preloadStart: Plugin = {
  name: "preload-start",
  transformIndexHtml: {
    order: "post",
    handler(_html, { bundle }) {
      const start = Object.values(bundle ?? {}).find(
        (f) =>
          f.type === "chunk" && f.facadeModuleId?.endsWith("/src/start.tsx")
      )
      if (!start) return
      return [
        {
          tag: "link",
          attrs: {
            rel: "modulepreload",
            crossorigin: true,
            href: "/" + start.fileName,
          },
          injectTo: "head",
        },
      ]
    },
  },
}

export default defineConfig({
  plugins: [react(), tailwindcss(), preloadStart],
  resolve: {
    alias: {
      "@": resolve(import.meta.dirname, "./src"),
    },
  },
  // The Go program embeds ../internal/app/web.
  build: {
    outDir: "../internal/app/web",
    emptyOutDir: true,
    chunkSizeWarningLimit: 1200,
  },
  server: { proxy: { "/api": "http://127.0.0.1:8080" } },
})
