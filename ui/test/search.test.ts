import assert from "node:assert/strict"
import test from "node:test"
import { fold, rank, ranked } from "../src/lib/search.ts"

const page = (title: string, path: string) => [title, path]
const nike = page(
  "Nike's Crisis and Downfall: DTC Strategy and Brand Decline",
  "/posts/nikes-crisis-and-the-economics-of-brand-decay/"
)
const kelly = page(
  "Kelly Criterion Limits: When Bet Sizing Fails Under Uncertainty",
  "/posts/kelly-criterion-limits/"
)
const links = page("Links", "/link")
const same = (names: string[]) => names

test("case and accents do not count", () => {
  assert.equal(fold("Zürich ÉCOLE"), "zurich ecole")
  assert.ok(rank("zurich", ["Zürich", "CH-ZH"]) > 0)
  assert.ok(rank("ZÜRICH", ["Zurich", "CH-ZH"]) > 0)
})

test("letters spread over a name match nothing", () => {
  assert.ok(rank("nike", nike, "Page") > 0)
  assert.equal(rank("nike", kelly, "Page"), 0)
  assert.equal(rank("nike", links, "Page"), 0)
  assert.deepEqual(
    ranked("nike", [kelly, links, nike], same, "Page").map((m) => m.item),
    [nike]
  )
})

test("every word has to match, in any order", () => {
  assert.ok(rank("crisis nike", nike) > 0)
  assert.ok(rank("NIKE brand", nike) > 0)
  assert.equal(rank("nike kelly", nike), 0)
})

test("a group's name counts where its words start", () => {
  assert.ok(rank("page nike", nike, "Page") > 0)
  assert.ok(rank("coun", ["Switzerland", "CH"], "Country") > 0)
  assert.ok(rank("country swi", ["Switzerland", "CH"], "Country") > 0)
  assert.equal(rank("o", ["Use dark appearance"], "Actions"), 0)
  assert.equal(rank("ountry", ["Switzerland", "CH"], "Country"), 0)
  // Below any match of the item's own names.
  assert.ok(
    rank("page", ["Pages", "/pages"], "Page") > rank("page", links, "Page")
  )
})

test("the best match comes first", () => {
  const exact = page("AI", "/ai")
  const start = page("AI Bubble 2026", "/posts/ai-bubble")
  const word = page("Jevons Paradox in AI", "/posts/jevons")
  const inside = page("When Bet Sizing Fails", "/posts/sizing")
  const path = page("Essays", "/posts/ai-essays")
  assert.deepEqual(
    ranked("ai", [inside, path, word, start, exact], same).map(
      (m) => m.item[0]
    ),
    [
      "AI",
      "AI Bubble 2026",
      "Jevons Paradox in AI",
      "Essays",
      "When Bet Sizing Fails",
    ]
  )
  // Words at the start of words beat the same words inside them.
  assert.ok(
    rank("bet siz", inside) > rank("et iz", inside) && rank("et iz", inside) > 0
  )
  // A title counts more than an address.
  assert.ok(rank("links", links) > rank("link", page("Archive", "/link")))
})

test("equal matches and an empty search keep the order", () => {
  const a = page("Go one", "/a")
  const b = page("Go two", "/b")
  assert.deepEqual(
    ranked("go", [b, a], same).map((m) => m.item),
    [b, a]
  )
  assert.deepEqual(
    ranked("  ", [kelly, nike], same).map((m) => m.item),
    [kelly, nike]
  )
})
