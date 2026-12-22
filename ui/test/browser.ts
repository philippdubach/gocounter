// A small fake browser with a clock we control, enough to run script.js.
import { readFileSync } from "node:fs"
import vm from "node:vm"

const file =
  process.env.SCRIPT ?? new URL("../public/script.js", import.meta.url)
const source = readFileSync(file, "utf8")

type Listener = (e: object) => void
type Entry = { startTime?: number; [key: string]: unknown }

class FakeElement {
  attributes: Record<string, string>
  dataset: Record<string, string>
  constructor(
    attributes: Record<string, string> = {},
    dataset: Record<string, string> = {}
  ) {
    this.attributes = attributes
    this.dataset = dataset
  }
  get href() {
    return this.attributes.href
  }
  get id() {
    return this.attributes.id ?? ""
  }
  getAttribute(name: string) {
    const event = {
      "data-gocounter-event": "gocounterEvent",
      "data-gocounter-detail": "gocounterDetail",
    }[name]
    return (event ? this.dataset[event] : this.attributes[name]) ?? null
  }
  closest(selector: string) {
    if (selector === "a[href]") return this.attributes.href ? this : null
    return this.dataset.gocounterEvent ? this : null
  }
}
class FakeScript extends FakeElement {}
class FakeCollection {}

type Sent = {
  k: "view" | "event" | "engage" | "speed"
  v: string
  p?: string
  r?: string
  t?: string
  n?: string
  x?: string
  lcp?: number
  inp?: number
  cls?: number
  ttfb?: number
  load?: number
  f?: Record<string, string>
  d?: number
  y?: number
}

class Target {
  listeners = new Map<string, Listener[]>()
  addEventListener(type: string, fn: Listener) {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  removeEventListener(type: string, fn: Listener) {
    const rest = (this.listeners.get(type) ?? []).filter((f) => f !== fn)
    this.listeners.set(type, rest)
  }
  fire(type: string, event: object = {}) {
    for (const fn of this.listeners.get(type) ?? []) fn(event)
  }
}

export class Browser {
  sent: Sent[] = []
  sentTo = new Set<string>()
  now = 1_000_000
  timers = new Map<number, { at: number; every?: number; fn: () => void }>()
  window = new Target()
  document: Target & { title: string; hidden: boolean }
  location = {
    href: "",
    hostname: "example.com",
    pathname: "/a",
    search: "",
    hash: "",
  }
  storage = new Map<string, string>()
  fetches: string[] = []
  skipToken: string
  canonical = ""
  articleHeight = 2000
  articleTop = 0
  layoutReads = 0
  observers = new Map<string, (e: Entry[]) => void>()
  canMeasure: string[]
  private context: vm.Context

  constructor({
    prerendering = false,
    skip = false,
    hostname = "",
    address = "/a",
    canonical = "",
    params = "",
    before = "",
    track = "",
    endpoint = "",
    omit = "",
    wait = "",
    skipToken = "a".repeat(64),
    answer = 403, // To a token that is wrong.
    fields = {} as Record<string, string>,
    hidden = false,
    canMeasure = [] as string[],
    navigation = {} as Entry,
    visibility = [] as Entry[],
  } = {}) {
    this.canMeasure = canMeasure
    this.skipToken = skipToken
    if (hostname) this.location.hostname = hostname
    if (skip) this.storage.set("gocounter-skip", "1")
    this.canonical = canonical
    this.visit(address)
    // eslint-disable-next-line @typescript-eslint/no-this-alias
    const browser = this
    const article = {
      getBoundingClientRect: () => {
        browser.layoutReads++
        return { height: browser.articleHeight, top: browser.articleTop }
      },
    }
    const script = Object.assign(new FakeScript(), {
      src: "https://stats.example.com/script.js",
      attributes: Object.entries(fields).map(([name, value]) => ({
        name: `data-field-${name}`,
        value,
      })),
      dataset: {
        site: "example.com",
        ...(params && { params }),
        ...(track && { track }),
        ...(endpoint && { endpoint }),
        ...(omit && { omit }),
        ...(wait && { wait }),
      },
    })
    // As in a browser, the values belong to the prototype, where an element
    // that hides them on document does not reach.
    class FakeDocument extends Target {
      #title = "A"
      #hidden = hidden
      get currentScript() {
        return script
      }
      get referrer() {
        return "https://news.ycombinator.com/"
      }
      get prerendering() {
        return prerendering
      }
      get title() {
        return this.#title
      }
      set title(title) {
        this.#title = title
      }
      get hidden() {
        return this.#hidden
      }
      set hidden(hidden) {
        this.#hidden = hidden
      }
      querySelectorAll(selector: string) {
        if (!selector.startsWith("link")) return [article]
        const link = { getAttribute: () => browser.canonical }
        return browser.canonical ? [link] : []
      }
    }
    const document = (this.document = new FakeDocument())
    let id = 0
    const add = (fn: () => void, ms: number, every?: number) => {
      this.timers.set(++id, { at: this.now + ms, every, fn })
      return id
    }
    const visit = (_: unknown, __: string, path: string) => this.visit(path)
    const sandbox: Record<string, unknown> = {
      document: this.document,
      location: this.location,
      history: { pushState: visit, replaceState: visit },
      navigator: {
        webdriver: false,
        sendBeacon: (url: string, body: string) => {
          this.sentTo.add(url)
          this.sent.push(JSON.parse(body) as Sent)
          return true
        },
      },
      localStorage: {
        getItem: (k: string) => this.storage.get(k) ?? null,
        setItem: (k: string, v: string) => this.storage.set(k, v),
        removeItem: (k: string) => this.storage.delete(k),
      },
      fetch: (url: string) => {
        this.fetches.push(url)
        const u = new URL(url)
        const ok =
          u.pathname.endsWith("/api/skip") &&
          u.searchParams.get("site") === "example.com" &&
          u.searchParams.get("token") === this.skipToken
        const status = ok ? 204 : answer
        return Promise.resolve({ ok: status < 300, status } as Response)
      },
      innerHeight: 1000,
      innerWidth: 1200,
      addEventListener: this.window.addEventListener.bind(this.window),
      removeEventListener: this.window.removeEventListener.bind(this.window),
      EventTarget: Target,
      Document: FakeDocument,
      setTimeout: (fn: () => void, ms: number) => add(fn, ms),
      setInterval: (fn: () => void, ms: number) => add(fn, ms, ms),
      clearTimeout: (n: number) => this.timers.delete(n),
      Date: { now: () => this.now },
      Element: FakeElement,
      Node: FakeElement,
      HTMLScriptElement: FakeScript,
      HTMLCollection: FakeCollection,
      performance: {
        getEntriesByType: (type: string) =>
          type === "navigation"
            ? [navigation]
            : type === "visibility-state"
              ? visibility
              : [],
      },
      PerformanceObserver: class {
        static supportedEntryTypes = canMeasure
        fn: (list: object) => void
        constructor(fn: (list: object) => void) {
          this.fn = fn
        }
        observe({ type }: { type: string }) {
          if (!canMeasure.includes(type)) throw new TypeError(type)
          browser.observers.set(type, (e) => this.fn({ getEntries: () => e }))
        }
        takeRecords = () => []
      },
      URL,
      URLSearchParams,
      crypto,
    }
    sandbox.window = sandbox
    // An element with this name, which a reader posted.
    sandbox.hide = (name: string, element: object) =>
      Object.defineProperty(document, name, {
        get: () => element,
        set: (v) =>
          Object.getOwnPropertyDescriptor(
            FakeDocument.prototype,
            name
          )?.set?.call(document, v),
      })
    sandbox.submit = (form: object) => document.fire("submit", { target: form })
    this.context = vm.createContext(sandbox)
    vm.runInContext(before, this.context)
    vm.runInContext(source, this.context)
  }

  private visit(address: string) {
    const url = new URL(address, `https://${this.location.hostname}`)
    const { href, pathname, search, hash } = url
    Object.assign(this.location, { href, pathname, search, hash })
  }

  run(code: string) {
    vm.runInContext(code, this.context)
  }

  // Moves the clock, running timers in order.
  wait(ms: number) {
    const end = this.now + ms
    for (;;) {
      const next = [...this.timers].sort((a, b) => a[1].at - b[1].at)[0]
      if (!next || next[1].at > end) break
      const [id, t] = next
      this.now = t.at
      if (t.every) t.at += t.every
      else this.timers.delete(id)
      t.fn()
    }
    this.now = end
  }

  go(path: string, title = path) {
    this.run(`history.pushState(null, "", ${JSON.stringify(path)})`)
    this.document.title = title
  }

  hide() {
    this.document.hidden = true
    this.document.fire("visibilitychange")
  }

  show() {
    this.document.hidden = false
    this.document.fire("visibilitychange")
  }

  // The browser reports measurements.
  measure(type: string, ...entries: Entry[]) {
    this.observers.get(type)?.(entries)
  }

  click(
    attributes: Record<string, string>,
    dataset: Record<string, string> = {},
    type = "click"
  ) {
    const target = new FakeElement(attributes, dataset)
    this.document.fire(type, { target, button: type === "auxclick" ? 1 : 0 })
  }

  input() {
    this.window.fire("scroll")
  }

  // "view /a", "engage 5s 50%": short enough to compare whole visits.
  log() {
    return this.sent.map((s) =>
      s.k === "engage"
        ? `engage ${s.d}s ${s.y}%`
        : s.k === "speed"
          ? "speed"
          : `${s.k} ${s.n ? s.n + " " : ""}${s.p}`
    )
  }
}
