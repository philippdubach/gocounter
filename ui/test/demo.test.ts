import assert from "node:assert/strict"
import test from "node:test"
import { demoKey } from "../src/lib/demo-key.ts"

// The same keys as TestDemoKey in internal/app/demo_test.go.
test("demoKey matches the Go generator", async () => {
  const q = (tz: string) =>
    new URLSearchParams({
      site: "blog.example.com",
      tz,
      from: "2026-12-13",
      to: "2026-12-19",
      "f.country": "CH",
    })
  const today = "2026-12-19"
  assert.equal(
    await demoKey("/api/stats", q("Europe/Zurich"), today),
    "77f9a2433dc6c3f2"
  )
  assert.equal(
    await demoKey("/api/stats", q("America/Lima"), today),
    "77f9a2433dc6c3f2"
  )
  assert.equal(
    await demoKey("/api/viewer", new URLSearchParams(), today),
    "b33e24c34489533a"
  )
})
