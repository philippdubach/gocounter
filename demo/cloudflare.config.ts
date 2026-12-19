// The demo at gocounter.philippd.workers.dev: the files in dist, without a server.
// .github/workflows/demo.yml builds them and runs "npm run deploy".
import { defineConfig } from "cf/config"

export default defineConfig({
  worker: {
    name: "gocounter",
    compatibilityDate: "2026-12-19",
    // A missing answer must stay a 404, not turn into index.html.
    assets: { notFoundHandling: "none" },
    workersDev: true,
    previewUrls: false,
  },
})
