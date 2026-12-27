import assert from "node:assert/strict"
import { test } from "node:test"
import { slowestPages } from "../src/lib/slowest.ts"

const page = (value: string, lcp?: number, lcpViews?: number) => ({
  value,
  visitors: 1,
  previous: 0,
  views: 100,
  lcp,
  lcpViews,
})
const names = (...pages: ReturnType<typeof page>[]) =>
  slowestPages(pages).map((p) => p.value)

test("lists slow pages, the slowest first, four at most", () => {
  assert.deepEqual(
    names(
      page("/a", 3000, 20),
      page("/b", 5000, 20),
      page("/good", 2500, 20),
      page("/c", 4000, 20),
      page("/d", 2600, 20),
      page("/e", 2700, 20)
    ),
    ["/b", "/c", "/a", "/e"]
  )
})

test("leaves out pages that few views measured", () => {
  assert.deepEqual(
    names(page("/nine", 9000, 9), page("/ten", 3000, 10), page("/none")),
    ["/ten"]
  )
  assert.deepEqual(names(page("/two", 5227, 2)), [])
})
