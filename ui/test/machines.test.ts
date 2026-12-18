import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import test from "node:test"
import {
  nameOf,
  readPeriod,
  unitsFor,
  type Filter,
  type PresetKey,
  type Row,
  type Stats,
} from "../src/lib/stats.ts"
import { moved, orderOf, parts, partsIn } from "../src/lib/parts.ts"
import type { View } from "../src/lib/view.ts"
import {
  nextDateRange,
  rangeWith,
  type DateRange,
} from "../src/machines/date-range.ts"
import {
  contentOf,
  nextReport,
  type Report,
  type ReportEvent,
} from "../src/machines/report.ts"
import {
  nextSession,
  type Session,
  type SessionEvent,
} from "../src/machines/session.ts"
import {
  nextAnswer,
  type Answer,
  type AnswerEvent,
} from "../src/machines/answer.ts"
import { nextEdit, type Edit, type EditEvent } from "../src/machines/edit.ts"
import { nextSaving, type Saving } from "../src/machines/saving.ts"
import { nextDns, type Dns, type DnsEvent } from "../src/machines/dns.ts"

// The states passed through, starting from the first one.
function walk<S extends { state: string }, E>(
  next: (s: S, e: E) => S,
  from: S,
  events: E[]
) {
  const states = [from]
  for (const e of events) states.push(next(states.at(-1)!, e))
  return { names: states.slice(1).map((s) => s.state), last: states.at(-1)! }
}

const session = (from: Session, ...events: SessionEvent[]) =>
  walk(nextSession, from, events)
const settings = {
  period: "30",
  chart: "line",
  bars: "joined",
  column: "goal",
  summary: "shown",
  order: "",
  theme: "stone",
} as const
const sites: SessionEvent = {
  type: "sites",
  viewer: { owner: true, sites: ["a.com"], settings },
}
const asGuest: SessionEvent = {
  type: "sites",
  viewer: { owner: false, sites: ["a.com"], settings },
}
const refused: SessionEvent = { type: "refused" }
const submit: SessionEvent = { type: "submit" }
const noAnswer: SessionEvent = { type: "failed", message: "No answer." }

test("session: signing in after a wrong password", () => {
  const { names } = session(
    { state: "checking" },
    refused,
    submit,
    noAnswer,
    submit,
    sites,
    refused
  )
  assert.deepEqual(names, [
    "signedOut",
    "signingIn",
    "rejected",
    "signingIn",
    "ready",
    "signedOut",
  ])
})

test("session: a code after the password", () => {
  const codeNeeded: SessionEvent = { type: "codeNeeded" }
  const { names, last } = session(
    { state: "checking" },
    asGuest,
    { type: "signIn" },
    codeNeeded, // Nothing was sent.
    submit,
    codeNeeded,
    submit,
    { type: "back" }, // Not while the code is checked.
    { type: "failed", message: "That code is not right." },
    submit,
    sites
  )
  assert.deepEqual(names, [
    "ready",
    "signedOut",
    "signedOut",
    "signingIn",
    "codeNeeded",
    "checkingCode",
    "checkingCode",
    "codeRejected",
    "checkingCode",
    "ready",
  ])
  assert.ok(last.state === "ready" && last.viewer.owner)
  for (const state of ["codeNeeded", "codeRejected"] as const) {
    const guest = { owner: false, sites: ["a.com"], settings } as const
    const from = { state, guest: { ...guest, sites: ["a.com"] }, message: "" }
    assert.equal(nextSession(from, { type: "back" }).state, "ready")
  }
  assert.equal(
    session({ state: "checkingCode" }, refused).last.state,
    "rejected",
    "the cookie was dropped"
  )
})

test("session: says so when the browser drops the cookie", () => {
  const { last } = session({ state: "signedOut" }, submit, refused)
  assert.equal(last.state, "rejected")
  assert.match("message" in last ? last.message : "", /cookies/)
})

test("session: a server that is down keeps its message while retrying", () => {
  const { names, last } = session({ state: "checking" }, noAnswer, {
    type: "check",
  })
  assert.deepEqual(names, ["failed", "retrying"])
  assert.equal("message" in last && last.message, "No answer.")
  assert.equal(nextSession(last, noAnswer).state, "failed")
  assert.equal(nextSession(last, sites).state, "ready")
})

const loaded = (url: string, at = 0): ReportEvent => ({
  type: "loaded",
  result: { url, at, view: {} as View, stats: {} as Stats },
})
const failed = (url: string): ReportEvent => ({
  type: "failed",
  url,
  message: "No answer.",
})
const open = (url: string): ReportEvent => ({ type: "open", url })
const retry: ReportEvent = { type: "retry" }
const report = (...events: ReportEvent[]) =>
  walk(nextReport, { state: "loading", url: "a" } as Report, events)

test("report: the last numbers stay while another view loads", () => {
  const { names, last } = report(loaded("a"), open("b"), loaded("b"))
  assert.deepEqual(names, ["shown", "switching", "shown"])
  assert.equal("last" in last && last.last?.url, "b")
})

test("report: ignores answers for a view that is no longer open", () => {
  const { names, last } = report(
    loaded("a"),
    open("b"),
    open("c"),
    loaded("b"),
    failed("b")
  )
  assert.deepEqual(names.slice(2), ["switching", "switching", "switching"])
  assert.equal("last" in last && last.last?.url, "a")
})

test("report: a failed refresh keeps the numbers", () => {
  assert.deepEqual(
    report(loaded("a"), failed("a"), retry, failed("a"), retry, loaded("a"))
      .names,
    ["shown", "stale", "retrying", "stale", "retrying", "shown"]
  )
})

test("report: a view that cannot load can be retried or left", () => {
  assert.deepEqual(
    report(failed("a"), retry, loaded("a"), open("b"), failed("b"), open("a"))
      .names,
    ["failed", "loading", "shown", "switching", "failed", "shown"]
  )
})

test("report: opening the open view or retrying a good one does nothing", () => {
  const { last } = report(loaded("a"))
  assert.equal(nextReport(last, open("a")), last)
  assert.equal(nextReport(last, retry), last)
})

test("content: what a loaded view shows", () => {
  const of = (hasData: boolean, visitors: number, filtered: boolean) =>
    contentOf({
      stats: { hasData, totals: { visitors } },
      view: { filters: filtered ? [["page", "/"]] : [] },
    })
  assert.equal(of(false, 0, true), "setup")
  assert.equal(of(true, 0, true), "noMatch")
  assert.equal(of(true, 0, false), "noVisits")
  assert.equal(of(true, 1, true), "report")
})

test("date range: two picks in any order, and closing forgets the first", () => {
  const early = new Date(2026, 0, 1)
  const late = new Date(2026, 0, 9)
  let s: DateRange = { state: "closed" }
  s = nextDateRange(s, { type: "open" })
  assert.equal(rangeWith(s, late), undefined)
  s = nextDateRange(s, { type: "pick", day: late })
  assert.equal(s.state, "pickingLast")
  assert.deepEqual(rangeWith(s, early), [early, late])
  assert.deepEqual(rangeWith(s, late), [late, late])
  assert.equal(nextDateRange(s, { type: "pick", day: early }).state, "closed")
  s = nextDateRange(nextDateRange(s, { type: "close" }), { type: "open" })
  assert.equal(s.state, "pickingFirst")
})

test("session: a guest can sign in, and the owner stays signed in", () => {
  const { names } = session(
    { state: "checking" },
    asGuest,
    { type: "signIn" },
    submit,
    sites,
    { type: "signIn" }
  )
  assert.deepEqual(names, ["ready", "signedOut", "signingIn", "ready", "ready"])
})

test("session: a saved setting changes only that setting", () => {
  const { last } = session({ state: "checking" }, sites, {
    type: "settings",
    settings: { chart: "bars" },
  })
  assert.equal(last.state, "ready")
  assert.deepEqual(last.state === "ready" && last.viewer.settings, {
    ...settings,
    chart: "bars",
  })
  // Before the dashboard there is nothing to change.
  const before = session(
    { state: "signedOut" },
    {
      type: "settings",
      settings: { chart: "bars" },
    }
  )
  assert.equal(before.last.state, "signedOut")
})

type Choice = { a: string; b: string }

test("saving: one request at a time, and the last change is sent last", () => {
  const { names, last } = walk<
    Saving<Choice>,
    Parameters<typeof nextSaving<Choice>>[1]
  >(nextSaving, { state: "saved" }, [
    { type: "change", part: { a: "1" } },
    { type: "change", part: { b: "1" } },
    { type: "change", part: { b: "2" } },
  ])
  assert.deepEqual(names, ["saving", "saving", "saving"])
  assert.deepEqual(last, {
    state: "saving",
    sending: { a: "1" },
    waiting: { b: "2" },
  })
  const after = walk(nextSaving<Choice>, last, [
    { type: "done" },
    { type: "done" },
  ])
  assert.deepEqual(after.names, ["saving", "saved"])
})

test("saving: a failure keeps what was not saved, and tries it again", () => {
  const from: Saving<Choice> = {
    state: "saving",
    sending: { a: "1" },
    waiting: { b: "1" },
  }
  const failed = nextSaving(from, { type: "failed", message: "No answer." })
  assert.deepEqual(failed, {
    state: "failed",
    message: "No answer.",
    unsent: { a: "1", b: "1" },
  })
  assert.deepEqual(nextSaving(failed, { type: "retry" }), {
    state: "saving",
    sending: { a: "1", b: "1" },
    waiting: null,
  })
  // A new change sends the old ones with it.
  assert.deepEqual(nextSaving(failed, { type: "change", part: { a: "2" } }), {
    state: "saving",
    sending: { a: "2", b: "1" },
    waiting: null,
  })
  // An answer that comes late changes nothing.
  assert.equal(nextSaving({ state: "saved" }, { type: "done" }).state, "saved")
})

test("session: still a guest after signing in means the cookie was dropped", () => {
  const { last } = session({ state: "signedOut" }, submit, asGuest)
  assert.equal(last.state, "rejected")
  assert.match("message" in last ? last.message : "", /cookies/)
})

const pageEdit = (...events: EditEvent<string>[]) =>
  walk(
    nextEdit,
    { state: "closed", subject: "", opened: 0 } as Edit<string>,
    events
  )

test("edit: asks, fails, tries again", () => {
  const { names, last } = pageEdit(
    { type: "submit", task: "delete" }, // Nothing was asked yet.
    { type: "open", subject: "delete" },
    { type: "submit", task: "delete" },
    { type: "failed", message: "No answer." },
    { type: "submit", task: "delete" }
  )
  assert.deepEqual(names, ["closed", "asking", "working", "failed", "working"])
  assert.equal(last.subject, "delete")
  assert.equal(last.opened, 1, "a failed form is not made anew")
  assert.equal(last.state === "working" && last.task, "delete")
  assert.equal(nextEdit(last, { type: "done" }).state, "closed")
})

test("edit: cannot be closed while it runs", () => {
  const { names } = pageEdit(
    { type: "open", subject: "merge" },
    { type: "submit", task: "delete" },
    { type: "close" },
    { type: "failed", message: "No answer." },
    { type: "close" }
  )
  assert.deepEqual(names, ["asking", "working", "working", "failed", "closed"])
})

test("chart units give two points or more, and not too many", () => {
  const units = (from: string, to: string) => unitsFor({ from, to }).join(" ")
  assert.equal(units("2026-03-29", "2026-03-29"), "hour")
  assert.equal(units("2026-03-01", "2026-03-30"), "hour day week")
  assert.equal(units("2026-01-01", "2026-12-31"), "day week month")
  assert.equal(units("2016-01-01", "2026-12-31"), "week month")
  const day = { key: "24h", from: "2026-03-28", to: "2026-03-29" } as const
  assert.deepEqual(unitsFor(day), ["hour"])
})

test("the dashboard opens with the period from the settings", () => {
  const read = (search: string, usual: PresetKey) =>
    readPeriod(new URLSearchParams(search), "2026-03-29", usual)
  assert.equal(read("", "24h").phrase, "in the last 24 hours")
  assert.equal(read("", "24h").from, "2026-03-28")
  assert.equal(read("", "7").label, "Last 7 days")
  assert.equal(read("days=1", "7").label, "Today", "the address goes first")
  assert.equal(read("days=5", "7").label, "Last 7 days")
  assert.equal(read("from=2026-03-01&to=2026-03-02", "7").kind, "range")
})

test("a version is named with its browser, a region by its name", () => {
  const filters: Filter[] = [
    ["browser", "Firefox"],
    ["country", "CH"],
  ]
  const rows = [{ value: "CH-ZH", title: "Zurich" }] as Row[]
  assert.equal(nameOf("browserVersion", "140", filters), "Firefox 140")
  assert.equal(nameOf("browserVersion", "", filters), "Unknown")
  assert.equal(nameOf("region", "CH-ZH", filters, rows), "Zurich")
  assert.equal(nameOf("region", "CH-BE", filters, rows), "CH-BE")
})

test("edit: every opening has its own form and the words stay while closing", () => {
  const { last } = pageEdit(
    { type: "open", subject: "first" },
    { type: "close" },
    { type: "open", subject: "second" },
    { type: "close" }
  )
  assert.deepEqual(last, { state: "closed", subject: "second", opened: 2 })
})

const panel = (...events: AnswerEvent<string>[]) =>
  walk(nextAnswer, { state: "idle", url: null } as Answer<string>, events)

test("answer: the last one stays while another question loads", () => {
  const { names, last } = panel(
    { type: "ask", url: "a" },
    { type: "loaded", url: "a", data: "A" },
    { type: "ask", url: "b" },
    { type: "loaded", url: "a", data: "late" },
    { type: "ask", url: "c" }
  )
  assert.deepEqual(names, [
    "loading",
    "shown",
    "switching",
    "switching",
    "switching",
  ])
  assert.deepEqual(last, { state: "switching", url: "c", data: "A" })
})

test("answer: fails, is asked again, and can ask nothing", () => {
  const { names } = panel(
    { type: "retry" }, // Nothing failed.
    { type: "ask", url: "a" },
    { type: "failed", url: "a", message: "No answer." },
    { type: "retry" },
    { type: "failed", url: "b", message: "late" },
    { type: "loaded", url: "a", data: "A" },
    { type: "ask", url: null }
  )
  assert.deepEqual(names, [
    "idle",
    "loading",
    "failed",
    "loading",
    "loading",
    "shown",
    "idle",
  ])
})

test("session: a guest can go back from the sign-in form", () => {
  const { names, last } = session(
    { state: "checking" },
    asGuest,
    { type: "signIn" },
    submit,
    { type: "back" }, // Not while the password is checked.
    { type: "failed", message: "That password is not right." },
    { type: "back" }
  )
  assert.deepEqual(names, [
    "ready",
    "signedOut",
    "signingIn",
    "signingIn",
    "rejected",
    "ready",
  ])
  assert.ok(last.state === "ready" && !last.viewer.owner)
  const owner = session({ state: "signedOut" }, { type: "back" })
  assert.equal(owner.last.state, "signedOut", "nobody to go back to")
})

test("the order of the page is read, changed and saved", () => {
  const keys = (order: string) => partsIn(order).map((p) => p.key)
  const usual = parts.map((p) => p.key)
  assert.deepEqual(keys(""), usual)
  assert.equal(orderOf(partsIn("")), "")
  const all = [...usual].reverse().join(",")
  assert.equal(orderOf(partsIn(all)), all)
  // From another version, or damaged: every part is there once.
  const mixed = keys("speed,gone,pages,pages,chart")
  assert.deepEqual(mixed.slice(0, 4), ["speed", "pages", "fields", "sources"])
  assert.deepEqual([...mixed].sort(), [...usual].sort())
  assert.equal(keys("speed,pages")[0], "chart", "missing from the start")

  const list = partsIn("")
  const down = moved(list, 0, 1)
  assert.deepEqual(down.slice(0, 2), [parts[1], parts[0]])
  assert.equal(orderOf(moved(down, 1, 0)), "")
  assert.equal(moved(list, 0, -1), list)
  assert.equal(moved(list, list.length - 1, list.length), list)
})

// Adding a state without describing it fails here.
test("dns: a record, a failed check, then verified", () => {
  const record: DnsEvent = {
    type: "record",
    record: "google-site-verification=a",
  }
  const failed: DnsEvent = { type: "failed", message: "not yet" }
  const { names, last } = walk(nextDns, { state: "idle", message: "" } as Dns, [
    { type: "ask" },
    { type: "ask" }, // A second click while waiting.
    record,
    { type: "check" },
    failed,
    { type: "check" },
    { type: "check" },
    { type: "verified" },
  ])
  assert.deepEqual(names, [
    "asking",
    "asking",
    "shown",
    "checking",
    "shown",
    "checking",
    "checking",
    "verified",
  ])
  assert.deepEqual(last, { state: "verified" })
})

test("dns: a failed ask goes back with its message, and late answers change nothing", () => {
  const idle = nextDns({ state: "asking" }, { type: "failed", message: "off" })
  assert.deepEqual(idle, { state: "idle", message: "off" })
  const shown: Dns = { state: "shown", record: "r", message: "not yet" }
  assert.equal(nextDns(shown, { type: "verified" }), shown)
  assert.equal(nextDns(shown, { type: "record", record: "x" }), shown)
  assert.deepEqual(nextDns({ ...shown }, { type: "check" }), {
    state: "checking",
    record: "r",
  })
})

test("docs/state-machines.md has every state of every machine", () => {
  const root = new URL("../../", import.meta.url)
  const docs = readFileSync(new URL("docs/state-machines.md", root), "utf8")
  const folder = new URL("ui/src/machines/", root)
  for (const file of readdirSync(folder)) {
    const section = docs
      .split(/^###? /m)
      .find((s) => s.split("\n")[0].includes(`ui/src/machines/${file}`))
    assert.ok(section, `${file} has no section`)
    const code = readFileSync(new URL(file, folder), "utf8")
    const states = new Set(
      [...code.matchAll(/\| \{ state: "(\w+)"/g)].map((m) => m[1])
    )
    assert.ok(states.size > 1, `no states found in ${file}`)
    for (const s of states)
      assert.match(section, new RegExp(`\\b${s}\\b`), `${file}: ${s}`)
  }
})
