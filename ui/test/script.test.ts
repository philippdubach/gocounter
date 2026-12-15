import assert from "node:assert/strict"
import { test } from "node:test"
import { Browser } from "./browser.ts"

test("counts a view, then reading time and scroll when the page is hidden", () => {
  const b = new Browser()
  assert.deepEqual(b.log(), ["view /a"])
  assert.equal(b.sent[0].r, "https://news.ycombinator.com/")
  b.wait(5000)
  b.hide()
  assert.deepEqual(b.log(), ["view /a", "engage 5s 50%"])
  assert.equal(b.sent[1].v, b.sent[0].v)
})

test("does not count time while hidden, and sends nothing twice", () => {
  const b = new Browser()
  b.wait(5000)
  b.hide()
  b.wait(60_000)
  b.window.fire("pagehide")
  assert.equal(b.sent.length, 2)
  b.show()
  b.wait(3000)
  b.hide()
  assert.equal(b.log().at(-1), "engage 8s 50%")
})

test("stops counting after a minute without input", () => {
  const b = new Browser()
  b.wait(300_000)
  b.input()
  b.wait(10_000)
  b.hide()
  const { d } = b.sent.at(-1)!
  assert.ok(d! >= 68 && d! <= 71, `${d} seconds`)
})

test("a new path in a single-page app is a new view without a referrer", () => {
  const b = new Browser()
  b.wait(5000)
  b.go("/b", "B")
  b.wait(200)
  assert.deepEqual(b.log(), ["view /a", "engage 5s 50%", "view /b"])
  assert.equal(b.sent[2].t, "B")
  assert.equal(b.sent[2].r, "")
  assert.notEqual(b.sent[2].v, b.sent[0].v)
})

test("paths passed through quickly are not views", () => {
  const b = new Browser()
  b.wait(5000)
  b.go("/login")
  b.wait(20)
  b.go("/home")
  b.wait(200)
  assert.deepEqual(
    b.log().filter((l) => l.startsWith("view")),
    ["view /a", "view /home"]
  )
})

test("going there and straight back continues the same view", () => {
  const b = new Browser()
  b.wait(5000)
  b.go("/b")
  b.wait(20)
  b.go("/a")
  b.wait(5000)
  b.hide()
  assert.deepEqual(
    b.log().filter((l) => l.startsWith("view")),
    ["view /a"]
  )
  assert.equal(b.sent.at(-1)!.v, b.sent[0].v)
  assert.ok(b.sent.at(-1)!.d! >= 9)
})

test("a new query or hash on the same path is not a view", () => {
  const b = new Browser()
  b.go("/a?tab=2")
  b.go("/a#part")
  b.window.fire("popstate")
  b.wait(500)
  assert.deepEqual(b.log(), ["view /a"])
})

test("a prerendered page counts only once it is shown", () => {
  const b = new Browser({ prerendering: true })
  b.wait(5000)
  b.run(`gocounter("early")`)
  b.go("/a2")
  b.wait(500)
  assert.deepEqual(b.log(), [])
  b.document.fire("prerenderingchange")
  assert.deepEqual(b.log(), ["view /a2"])
})

test("returning through the back/forward cache is a new view", () => {
  const b = new Browser()
  b.wait(5000)
  b.hide()
  b.window.fire("pagehide", { persisted: true })
  b.show()
  b.window.fire("pageshow", { persisted: true })
  assert.deepEqual(b.log(), ["view /a", "engage 5s 50%", "view /a"])
})

test("the first pageshow is not a second view", () => {
  const b = new Browser()
  b.window.fire("pageshow", { persisted: false })
  assert.deepEqual(b.log(), ["view /a"])
})

test("events carry their name and path", () => {
  const b = new Browser()
  b.run(`gocounter("signup")`)
  assert.deepEqual(b.log(), ["view /a", "event signup /a"])
})

test("does nothing on local addresses or when the reader opted out", () => {
  for (const b of [
    new Browser({ skip: true }),
    new Browser({ hostname: "localhost" }),
  ]) {
    b.wait(5000)
    b.hide()
    assert.deepEqual(b.sent, [])
  }
})

// These two failed before the script had explicit states.
test("leaving right after a navigation still counts the new page", () => {
  const b = new Browser()
  b.wait(5000)
  b.go("/b")
  b.wait(20)
  b.hide()
  b.window.fire("pagehide", { persisted: false })
  assert.ok(b.log().includes("view /b"))
})

test("the next page's layout does not change the last page's scroll depth", () => {
  const b = new Browser()
  b.wait(4950)
  b.go("/b")
  b.articleHeight = 500 // The new page is short, so all of it is on screen.
  b.wait(80) // The one-second measurement falls in between.
  b.go("/a")
  b.articleHeight = 2000
  b.wait(5000)
  b.hide()
  assert.equal(b.sent.at(-1)!.y, 50)
})
