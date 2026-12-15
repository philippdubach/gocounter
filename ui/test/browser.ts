// A small fake browser with a clock we control, enough to run script.js.
import { readFileSync } from "node:fs"
import vm from "node:vm"

const file =
  process.env.SCRIPT ?? new URL("../public/script.js", import.meta.url)
const source = readFileSync(file, "utf8")

type Listener = (e: object) => void
type Sent = {
  k: "view" | "event" | "engage"
  v: string
  p?: string
  r?: string
  t?: string
  n?: string
  d?: number
  y?: number
}

class Target {
  listeners = new Map<string, Listener[]>()
  addEventListener = (type: string, fn: Listener) => {
    this.listeners.set(type, [...(this.listeners.get(type) ?? []), fn])
  }
  fire(type: string, event: object = {}) {
    for (const fn of this.listeners.get(type) ?? []) fn(event)
  }
}

export class Browser {
  sent: Sent[] = []
  now = 1_000_000
  timers = new Map<number, { at: number; every?: number; fn: () => void }>()
  window = new Target()
  document: Target & { title: string; hidden: boolean }
  location = { href: "", hostname: "example.com", pathname: "/a", search: "" }
  articleHeight = 2000
  articleTop = 0
  private context: vm.Context

  constructor({ prerendering = false, skip = false, hostname = "" } = {}) {
    if (hostname) this.location.hostname = hostname
    // eslint-disable-next-line @typescript-eslint/no-this-alias
    const browser = this
    const article = {
      getBoundingClientRect: () => ({
        height: browser.articleHeight,
        top: browser.articleTop,
      }),
    }
    this.document = Object.assign(new Target(), {
      currentScript: {
        src: "https://stats.example.com/script.js",
        dataset: { site: "example.com" },
      },
      documentElement: article,
      querySelectorAll: () => [article],
      title: "A",
      referrer: "https://news.ycombinator.com/",
      hidden: false,
      prerendering,
    })
    let id = 0
    const add = (fn: () => void, ms: number, every?: number) => {
      this.timers.set(++id, { at: this.now + ms, every, fn })
      return id
    }
    const visit = (_: unknown, __: string, path: string) => {
      this.location.pathname = path.split(/[?#]/)[0]
    }
    const sandbox: Record<string, unknown> = {
      document: this.document,
      location: this.location,
      history: { pushState: visit, replaceState: visit },
      navigator: {
        webdriver: false,
        sendBeacon: (_: string, body: string) => {
          this.sent.push(JSON.parse(body) as Sent)
          return true
        },
      },
      localStorage: { getItem: () => (skip ? "1" : null) },
      innerHeight: 1000,
      innerWidth: 1200,
      addEventListener: this.window.addEventListener,
      setTimeout: (fn: () => void, ms: number) => add(fn, ms),
      setInterval: (fn: () => void, ms: number) => add(fn, ms, ms),
      clearTimeout: (n: number) => this.timers.delete(n),
      Date: { now: () => this.now },
      Element: class {},
      URL,
      URLSearchParams,
      crypto,
    }
    sandbox.window = sandbox
    this.context = vm.createContext(sandbox)
    vm.runInContext(source, this.context)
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

  input() {
    this.window.fire("scroll")
  }

  // "view /a", "engage 5s 50%": short enough to compare whole visits.
  log() {
    return this.sent.map((s) =>
      s.k === "engage"
        ? `engage ${s.d}s ${s.y}%`
        : `${s.k} ${s.n ? s.n + " " : ""}${s.p}`
    )
  }
}
