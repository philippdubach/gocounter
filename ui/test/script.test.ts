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

const token = "a".repeat(64)
const flush = () => new Promise((resolve) => setImmediate(resolve))

test("a link with the site token leaves the device out until the count link", async () => {
  const out = new Browser({ address: `/a#gocounter-skip=${token}` })
  await flush()
  out.wait(5000)
  out.hide()
  assert.deepEqual(out.sent, [])
  assert.equal(out.storage.get("gocounter-skip"), "1")
  assert.equal(out.fetches.length, 1)
  assert.equal(out.location.hash, "", "the token stays in the address")
  const back = new Browser({
    skip: true,
    address: `/a#gocounter-count=${token}`,
  })
  await flush()
  assert.deepEqual(back.log(), ["view /a"])
  assert.equal(back.storage.size, 0)
})

test("a bare or wrong skip link does not change what is stored", async () => {
  const bare = new Browser({ address: "/a#gocounter-skip" })
  assert.deepEqual(bare.log(), ["view /a"])
  assert.equal(bare.storage.size, 0)
  assert.deepEqual(bare.fetches, [])
  const wrong = new Browser({ address: `/a#gocounter-skip=${"b".repeat(64)}` })
  await flush()
  assert.deepEqual(wrong.log(), ["view /a"])
  assert.equal(wrong.storage.size, 0)
  assert.equal(wrong.location.hash, `#gocounter-skip=${"b".repeat(64)}`)

  // A site that serves a copy of the script may answer 200 to any address.
  const page = new Browser({
    address: `/a#gocounter-skip=${"b".repeat(64)}`,
    answer: 200,
  })
  await flush()
  assert.deepEqual(page.log(), ["view /a"])
  assert.equal(page.storage.size, 0)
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

const pages = (b: Browser) =>
  b.sent.filter((s) => s.k === "view").map((s) => s.p)

test("the canonical link names the page", () => {
  for (const [canonical, want] of [
    ["https://example.com/post/", "/post/"],
    ["https://www.example.com/post/", "/post/"],
    ["/post/", "/post/"],
    ["https://example.com/?p=12", "/"],
    ["https://elsewhere.org/post/", "/a"], // Another site's page is not ours.
    ["https://[broken", "/a"],
  ]) {
    const b = new Browser({ canonical })
    b.run(`gocounter("signup")`)
    assert.deepEqual(
      b.sent.map((s) => s.p),
      [want, want],
      canonical
    )
  }
})

test("a canonical link that never changes does not swallow other pages", () => {
  const b = new Browser({ canonical: "https://example.com/" })
  b.go("/b")
  b.wait(200)
  b.go("/c")
  b.wait(200)
  assert.deepEqual(pages(b), ["/", "/b", "/c"])
})

test("a canonical link that changes with the page is followed", () => {
  const b = new Browser({ canonical: "/a/" })
  b.go("/b?from=menu")
  b.canonical = "/b/"
  b.wait(200)
  assert.deepEqual(pages(b), ["/a/", "/b/"])
})

test("only the chosen query parameters are part of the page", () => {
  const address = "/post?utm_source=x&page=2&token=secret&id=7"
  assert.deepEqual(pages(new Browser({ address })), ["/post"])
  // In the order of data-params, so that the order in a link does not matter.
  const b = new Browser({ address, params: "id, page" })
  b.go("/post?id=7&page=2#comments")
  b.wait(200)
  b.go("/post?id=8")
  b.wait(200)
  assert.deepEqual(pages(b), ["/post?id=7&page=2", "/post?id=8"])
})

test("chosen parameters are added to the canonical link", () => {
  const b = new Browser({
    address: "/post?id=7&page=2",
    canonical: "/post/?id=7",
    params: "page",
  })
  assert.deepEqual(pages(b), ["/post/?page=2"])
})

test("unlisted parameters on a canonical link are left out", () => {
  const b = new Browser({
    address: "/post?utm_source=x",
    canonical: "/post/?id=7&page=1&token=secret",
    params: "page",
  })
  assert.deepEqual(pages(b), ["/post/?page=1"])
})

test("a page brought back by the browser keeps its canonical name", () => {
  const b = new Browser({ canonical: "/a/" })
  b.window.fire("pagehide", { persisted: true })
  b.window.fire("pageshow", { persisted: true })
  assert.deepEqual(pages(b), ["/a/", "/a/"])
})

test("gocounterPage changes the path and the title", () => {
  const b = new Browser({
    before: `gocounterPage = ({ path, title }) =>
      path === "/a" ? { path: "/404" } : { title: title + "!" }`,
  })
  b.run(`gocounter("signup")`)
  b.go("/b", "B")
  b.wait(200)
  assert.deepEqual(
    b.sent.filter((s) => s.k !== "engage").map((s) => [s.p, s.t]),
    [
      ["/404", "A"],
      ["/404", "A"],
      ["/b", "B!"],
    ]
  )
})

test("gocounterPage can leave pages out", () => {
  const b = new Browser({
    before: `gocounterPage = ({ path }) => !path.startsWith("/a") && {}`,
  })
  b.wait(5000)
  b.run(`gocounter("signup")`)
  b.hide()
  b.show()
  assert.deepEqual(b.log(), [])
  b.go("/b")
  b.wait(20)
  b.go("/a") // Straight back: still not counted.
  b.wait(5000)
  b.hide()
  assert.deepEqual(b.log(), [])
  b.show()
  b.go("/b")
  b.wait(5000)
  b.go("/a")
  b.wait(5000)
  b.hide()
  assert.deepEqual(b.log(), ["view /b", "engage 5s 50%"])
})

test("a broken gocounterPage does not stop the counting", () => {
  const b = new Browser({ before: `gocounterPage = () => { throw 1 }` })
  assert.deepEqual(b.log(), ["view /a"])
})

const all = ["largest-contentful-paint", "layout-shift", "event", "first-input"]

test("sends what the site says about the page", () => {
  const b = new Browser({
    fields: { author: "Ann", topic: "Go|SQL" },
    before: `gocounterPage = ({ path }) => path === "/a" ? undefined
      : { fields: { topic: ["Maps", 3], member: true, author: null } }`,
  })
  b.run(`gocounter("signup")`)
  b.go("/b")
  b.run(`gocounter("early")`) // The site has not named this page yet.
  b.wait(200)
  b.run(`gocounter("signup")`)
  const first = { author: "Ann", topic: "Go|SQL" }
  const second = { author: "", topic: "Maps|3", member: "true" }
  assert.deepEqual(
    b.sent.filter((s) => "p" in s).map((s) => s.f),
    [first, first, first, second, second]
  )
})

test("says nothing of the load time if the reader left before its end", () => {
  const navigation = { responseStart: 100, loadEventEnd: 0 }
  const b = new Browser({ canMeasure: all, navigation })
  b.hide()
  b.show()
  navigation.loadEventEnd = 90_000
  b.measure("event", { interactionId: 1, duration: 90 })
  b.hide()
  const speed = b.sent.filter((s) => s.k === "speed")
  assert.equal(speed.length, 2)
  assert.ok(speed.every((s) => s.load === undefined))
})

test("measures the speed of the page that was loaded", () => {
  const b = new Browser({
    canMeasure: all,
    navigation: { responseStart: 120, loadEventEnd: 1500 },
  })
  b.measure("largest-contentful-paint", { startTime: 400 }, { startTime: 900 })
  // Two groups of jumps: the worse one counts, not their sum.
  b.measure(
    "layout-shift",
    { startTime: 1500, value: 0.1 },
    { startTime: 2000, value: 0.05 },
    { startTime: 2100, value: 9, hadRecentInput: true },
    { startTime: 9000, value: 0.1 }
  )
  b.measure(
    "event",
    { interactionId: 1, duration: 80 },
    { interactionId: 1, duration: 120 },
    { interactionId: 0, duration: 900 }
  )
  b.go("/b")
  b.wait(200)
  const speed = b.sent.filter((s) => s.k === "speed")
  assert.equal(speed.length, 1)
  assert.equal(speed[0].v, b.sent[0].v, "it belongs to the first page")
  assert.equal(speed[0].lcp, 900)
  assert.equal(speed[0].inp, 120)
  assert.equal(speed[0].ttfb, 120)
  assert.equal(speed[0].load, 1500)
  assert.ok(Math.abs(speed[0].cls! - 0.15) < 1e-9)

  b.hide()
  assert.equal(b.sent.filter((s) => s.k === "speed").length, 1, "unchanged")
  b.show()
  b.measure("event", { interactionId: 2, duration: 300 })
  b.hide()
  const last = b.sent.filter((s) => s.k === "speed").at(-1)!
  assert.equal(last.inp, 300)
  assert.equal(last.v, b.sent[0].v)
})

test("what appears after leaving is not part of loading", () => {
  const b = new Browser({ canMeasure: all })
  b.measure("largest-contentful-paint", { startTime: 400 })
  b.hide()
  b.show()
  b.measure("largest-contentful-paint", { startTime: 60_000 })
  b.measure("event", { interactionId: 1, duration: 90 })
  b.hide()
  const last = b.sent.filter((s) => s.k === "speed").at(-1)!
  assert.equal(last.lcp, 400)
  assert.equal(last.inp, 90)
})

test("a largest part long after the load says the tab was in the background", () => {
  // Safari, with the script added after the first input: no visibility records.
  const lcp = (...paints: number[]) => {
    const b = new Browser({
      canMeasure: all,
      navigation: { responseStart: 120, loadEventEnd: 660 },
    })
    b.measure(
      "largest-contentful-paint",
      ...paints.map((startTime) => ({ startTime }))
    )
    b.hide()
    return b.sent.find((s) => s.k === "speed")!
  }
  assert.equal(lcp(447_836).lcp, undefined)
  assert.equal(lcp(447_836).load, 660, "the rest still counts")
  assert.equal(lcp(400, 447_836).lcp, 400)
  assert.equal(lcp(60_000).lcp, 60_000, "a slow page within a minute")
})

test("data-wait=person counts the view only at the first input", () => {
  const b = new Browser({ wait: "person" })
  b.wait(10_000)
  b.run(`gocounter("early")`)
  assert.equal(b.sent.length, 0, "nothing before a person")
  assert.equal(b.timers.size, 0, "no timer")
  assert.equal(b.layoutReads, 0, "no layout read")

  b.window.fire("pointermove")
  b.window.fire("keydown")
  assert.deepEqual(b.log(), ["view /a"], "one view, at the first input")
  assert.equal(
    b.sent.find((s) => s.k === "view")?.r,
    "https://news.ycombinator.com/"
  )
  b.wait(5000)
  b.hide()
  assert.deepEqual(b.log(), ["view /a", "engage 5s 50%"])
})

test("data-wait=person sends nothing for a page nobody touched", () => {
  const b = new Browser({ wait: "person", canMeasure: all })
  b.measure("largest-contentful-paint", { startTime: 400 })
  b.wait(30_000)
  b.hide()
  b.show()
  b.hide()
  assert.deepEqual(b.sent, [])
})

test("data-wait=person measures speed from the load", () => {
  const b = new Browser({
    wait: "person",
    canMeasure: all,
    navigation: { responseStart: 120, loadEventEnd: 1500 },
  })
  b.measure("largest-contentful-paint", { startTime: 900 })
  b.wait(3000)
  b.window.fire("scroll")
  b.hide()
  const speed = b.sent.find((s) => s.k === "speed")!
  assert.equal(speed.v, b.sent[0].v, "it belongs to the view")
  assert.equal(speed.lcp, 900)
  assert.equal(speed.load, 1500)

  // A tab opened in the background is not measured, even if read later.
  const later = new Browser({ wait: "person", canMeasure: all, hidden: true })
  later.show()
  later.window.fire("touchstart")
  later.hide()
  assert.deepEqual(later.log(), ["view /a", "engage 0s 0%"])
})

test("leaves out one slow reaction in fifty", () => {
  const b = new Browser({ canMeasure: all })
  for (let i = 1; i <= 50; i++)
    b.measure("event", { interactionId: i, duration: i === 7 ? 999 : 50 + i })
  b.hide()
  assert.equal(b.sent.find((s) => s.k === "speed")!.inp, 100)
})

test("does not measure pages opened in the background or by old browsers", () => {
  const hidden = new Browser({ canMeasure: all, hidden: true })
  hidden.show()
  hidden.hide()
  assert.ok(!hidden.log().includes("speed"))
  const old = new Browser()
  old.hide()
  assert.ok(!old.log().includes("speed"))
})

test("a late script knows that the page was hidden before", () => {
  const speed = (
    visibility: { name: string; startTime: number }[],
    activationStart = 0
  ) => {
    const b = new Browser({
      canMeasure: all,
      navigation: { responseStart: 120, loadEventEnd: 5000, activationStart },
      visibility,
    })
    b.measure(
      "largest-contentful-paint",
      { startTime: 3400 },
      { startTime: 60_000 }
    )
    b.hide()
    return b.sent.find((s) => s.k === "speed")
  }
  const hidden = (startTime: number) => ({ name: "hidden", startTime })
  const visible = (startTime: number) => ({ name: "visible", startTime })

  assert.equal(speed([hidden(0), visible(59_000)]), undefined, "background")
  const left = speed([visible(0), hidden(4000), visible(59_000)])!
  assert.equal(left.lcp, 3400)
  assert.equal(left.load, undefined)
  assert.equal(left.ttfb, 120)
  // Loaded ahead, and shown after three seconds.
  const ahead = speed([hidden(0), visible(3000), hidden(50_000)], 3000)!
  assert.equal(ahead.lcp, 400)
  assert.equal(ahead.load, 2000)
})

test("counts links, downloads and forms only when asked", () => {
  const quiet = new Browser()
  quiet.click({ href: "https://other.org/x" })
  quiet.document.fire("submit", { target: null })
  assert.deepEqual(quiet.log(), ["view /a"])

  const b = new Browser({ track: "links, downloads,forms" })
  const events = () =>
    b.sent.filter((s) => s.k === "event").map((s) => `${s.n}: ${s.x}`)
  b.click({ href: "https://other.org/x?token=secret#y" })
  b.click({ href: "https://example.com/about" })
  b.click({ href: "https://example.com/files/Paper.PDF?v=2" })
  b.click({ href: "https://cdn.org/a.zip" }, {}, "auxclick")
  b.click({ href: "mailto:someone@other.org" })
  b.click({})
  b.click(
    { href: "https://other.org/buy" },
    { gocounterEvent: "buy", gocounterDetail: "top" }
  )
  assert.deepEqual(events(), [
    "Outbound link: other.org/x",
    "Download: /files/Paper.PDF",
    "Download: cdn.org/a.zip",
    "buy: top",
  ])

  // Fields of a form hide its own properties: <input name="id">.
  const field = "new Element({ name: 'x' })"
  const submit = (form: string) =>
    b.run(`{
      const form = new Element(${form})
      for (const name of ["closest", "getAttribute", "id", "dataset"])
        Object.defineProperty(form, name, { value: ${field} })
      submit(form)
    }`)
  submit(`{ name: "newsletter" }`)
  submit(`{ id: "search" }`)
  submit(`{}`)
  assert.deepEqual(events().slice(4), [
    "Form: newsletter",
    "Form: search",
    "Form: /a",
  ])
})

test("sends to another address if the site serves the script itself", () => {
  const to = (endpoint: string) => [...new Browser({ endpoint }).sentTo]
  const own = "https://stats.example.com/api/event"
  assert.deepEqual(to(""), [own])
  assert.deepEqual(to("https://other.example/gc/api/event"), [
    "https://other.example/gc/api/event",
  ])
  assert.deepEqual(to("https://"), [], "a broken one stops it without an error")
})

test("measures nothing that the site leaves out", () => {
  const b = new Browser({ canMeasure: all, omit: "reading, speed" })
  assert.equal(b.timers.size, 0, "no timer")
  assert.equal(b.observers.size, 0, "nothing observed")
  assert.equal(b.window.listeners.get("scroll"), undefined)
  b.input()
  b.wait(20_000)
  b.hide()
  b.show()
  b.go("/b")
  b.wait(200)
  b.run(`gocounter("signup")`)
  b.hide()
  assert.deepEqual(b.log(), ["view /a", "view /b", "event signup /b"])

  const some = new Browser({ canMeasure: all, omit: "speed" })
  some.wait(5000)
  some.hide()
  assert.deepEqual(some.log(), ["view /a", "engage 5s 50%"])
})

test("a browser that a program drives sends nothing", () => {
  for (const mark of [
    "navigator.webdriver = true",
    "window.callPhantom = () => {}",
    "window._phantom = {}",
    "window.__nightmare = {}",
    "document.__selenium_unwrapped = true",
    "document.__webdriver_evaluate = () => {}",
    "document.__driver_evaluate = () => {}",
  ]) {
    const b = new Browser({ before: mark })
    b.wait(5000)
    b.hide()
    assert.deepEqual(b.sent, [], mark)
  }
})

// Extensions lock, replace or remove what the script uses. The view must count all
// the same: whoever has such an extension would be missing on every visit.
test("counts the view when an extension changed the browser", () => {
  const broken = `() => { throw new Error("changed") }`
  for (const before of [
    `Object.freeze(history)`,
    `Object.defineProperty(history, "pushState", { value() {}, writable: false })`,
    `performance.getEntriesByType = ${broken}`,
    `performance.getEntriesByType = () => undefined`,
    `delete window.PerformanceObserver`,
    `Object.defineProperty(window, "localStorage", { get: ${broken} })`,
  ]) {
    const b = new Browser({ before })
    b.wait(5000)
    b.hide()
    assert.deepEqual(b.log(), ["view /a", "engage 5s 50%"], before)
  }
  for (const before of [
    `navigator.sendBeacon = ${broken}`,
    `navigator.sendBeacon = () => false`,
    `delete navigator.sendBeacon`,
  ]) {
    const b = new Browser({ before })
    assert.deepEqual(b.sent, [], before)
    assert.deepEqual(b.fetches, ["https://stats.example.com/api/event"], before)
  }
})

// Readers may post HTML without scripts. An element with a name or an id becomes
// a property of document and window, in place of what the browser has there.
test("elements that readers post change nothing", () => {
  const img = "new Element({ name: 'x' })"
  const stranger = `Object.assign(${img}, { src: "https://attacker.example/x", dataset: { site: "evil.example" } })`
  for (const before of [
    `hide("currentScript", ${stranger})`,
    `hide("title", ${img}); hide("referrer", ${img})`,
    `hide("hidden", ${img}); hide("prerendering", new HTMLCollection())`,
    `for (const name of ["addEventListener", "querySelectorAll", "querySelector", "documentElement"]) hide(name, ${img})`,
    `window.callPhantom = window._phantom = window.__nightmare = ${img}`,
    `document.__webdriver_evaluate = new HTMLCollection()`,
    `const frame = {}; window._phantom = frame.window = frame`,
    `window.phantom = { solana: {} }`, // A wallet that many people have.
  ]) {
    const b = new Browser({ before })
    b.wait(5000)
    b.hide()
    assert.deepEqual(b.log(), ["view /a", "engage 5s 50%"], before)
    assert.equal(b.sent[0].t, "A", before)
    assert.equal(b.sent[0].r, "https://news.ycombinator.com/", before)
    assert.deepEqual(
      [...b.sentTo],
      ["https://stats.example.com/api/event"],
      before
    )
  }
  // Prerendered, whatever an element says.
  const b = new Browser({
    prerendering: true,
    before: `hide("prerendering", ${img})`,
  })
  b.wait(5000)
  assert.deepEqual(b.sent, [])
})
