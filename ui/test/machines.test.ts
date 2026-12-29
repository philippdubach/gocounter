import assert from "node:assert/strict"
import { readdirSync, readFileSync } from "node:fs"
import test from "node:test"
import {
  nameOf,
  pagesBy,
  periodKey,
  pointPeriod,
  readFocus,
  readPeriod,
  stepKey,
  stepPeriod,
  unitsFor,
  type Filter,
  type PresetKey,
  type Row,
  type Stats,
  type Unit,
} from "../src/lib/stats.ts"
import {
  hiddenIn,
  moved,
  orderOf,
  parts,
  partsIn,
  toggled,
} from "../src/lib/parts.ts"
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
  firstAnswer,
  nextAnswer,
  openAnswer,
  type AnswerEvent,
} from "../src/machines/answer.ts"
import { nextEdit, type Edit, type EditEvent } from "../src/machines/edit.ts"
import { nextRefresh, type RefreshEvent } from "../src/machines/refresh.ts"
import { nextSaving, unsaved, type Saving } from "../src/machines/saving.ts"
import { nextDns, type Dns, type DnsEvent } from "../src/machines/dns.ts"
import { nextPalette, type PaletteState } from "../src/machines/palette.ts"
import { nextCopy } from "../src/machines/copy.ts"
import { nextOpenRow, rowIsOpen } from "../src/machines/open-row.ts"
import { nextRecovery } from "../src/machines/recovery.ts"
import {
  nextKeyChange,
  type KeyChange,
  type KeyChangeEvent,
} from "../src/machines/search-key.ts"
import {
  nextIgnoreChange,
  type IgnoreChange,
  type IgnoreChangeEvent,
} from "../src/machines/ignore.ts"
import {
  chartOf,
  focusAfter,
  nextChart,
  type Chart,
} from "../src/machines/chart.ts"
import { termsContentOf } from "../src/machines/search-terms.ts"
import { nextCompare, placesOf, type Compare } from "../src/machines/compare.ts"
import { screenOf } from "../src/machines/screen.ts"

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
  sort: "views",
  summary: "shown",
  order: "",
  hidden: "",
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
const edited: ReportEvent = { type: "edited" }
const seenIn = (r: Report) => r.seen.map((s) => s.url).join("")
const report = (...events: ReportEvent[]) =>
  walk(nextReport, { state: "loading", url: "a", seen: [] } as Report, events)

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

test("report: a view seen a moment ago shows its own numbers at once", () => {
  const seen = [loaded("a", 1), open("b"), loaded("b", 2), open("c")]
  const { names, last } = report(...seen, open("a"))
  assert.deepEqual(names.slice(2), ["shown", "switching", "shown"])
  assert.equal("last" in last && last.last?.at, 1)
  // Its refresh fails: the numbers stay, and their own time is told.
  const failing = nextReport(last, failed("a"))
  assert.equal(failing.state, "stale")
  assert.equal("last" in failing && failing.last?.at, 1)
  // Leaving a view that failed works the same way.
  const left = report(...seen, failed("c"), open("b")).last
  assert.equal(left.state, "shown")
  assert.equal("last" in left && left.last?.url, "b")
})

test("report: keeps ten answers, one for each view, for five minutes", () => {
  const visit = (url: string, at: number) => [open(url), loaded(url, at)]
  const many = [..."abcdefghijkl"].flatMap((url, i) => visit(url, i))
  assert.equal(seenIn(report(...many).last), "lkjihgfedc")
  assert.equal(seenIn(report(...many, ...visit("d", 20)).last), "dlkjihgfec")
  const minute = 60_000
  const { last } = report(
    loaded("a"),
    ...visit("b", 1),
    loaded("b", 5 * minute)
  )
  assert.equal(seenIn(last), "b")
  assert.equal(nextReport(last, open("a")).state, "switching")
})

test("report: an edit forgets the views seen, but not the open one", () => {
  const { names, last } = report(
    loaded("a"),
    open("b"),
    loaded("b"),
    edited,
    open("a")
  )
  assert.deepEqual(names.slice(2), ["shown", "shown", "switching"])
  assert.equal("last" in last && last.last?.url, "b")
  assert.equal(nextReport(last, open("b")).state, "switching")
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

test("session: signing out ends signed out, or says that it did not work", () => {
  const checking: Session = { state: "checking" }
  const signOut: SessionEvent = { type: "signOut" }
  const saved: SessionEvent = { type: "settings", settings: { period: "7" } }
  const { names, last } = session(checking, sites, signOut, signOut, saved)
  assert.deepEqual(names, ["ready", "signingOut", "signingOut", "signingOut"])
  assert.equal("viewer" in last && last.viewer.settings.period, "7")
  assert.equal(nextSession(last, refused).state, "signedOut")
  assert.equal(nextSession(last, noAnswer).state, "failed")
  assert.equal(nextSession(checking, signOut), checking)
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

test("saving: the page shows what the server does not have yet", () => {
  const at = (saving: Saving<Record<string, string>>) => unsaved(saving)
  assert.deepEqual(at({ state: "saved" }), {})
  assert.deepEqual(
    at({
      state: "saving",
      sending: { period: "7", chart: "bars" },
      waiting: { period: "90" },
    }),
    { period: "90", chart: "bars" }
  )
  const unsent = { period: "90" }
  assert.deepEqual(at({ state: "failed", message: "No.", unsent }), unsent)
})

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

test("a step goes as many days back or ahead, and never past today", () => {
  const today = "2026-03-29"
  const step = (search: string, way: "back" | "next") =>
    stepPeriod(readPeriod(new URLSearchParams(search), today, "30"), today, way)
  const range = (from: string, to: string) => ({ kind: "range", from, to })
  assert.deepEqual(step("days=1", "back"), range("2026-03-28", "2026-03-28"))
  assert.equal(step("days=1", "next"), null, "nothing after today")
  assert.deepEqual(
    step("from=2026-03-28&to=2026-03-28", "next"),
    { kind: "preset", key: "1" },
    "back to today, compared with yesterday up to this hour"
  )
  assert.deepEqual(step("days=7", "back"), range("2026-03-16", "2026-03-22"))
  assert.deepEqual(step("from=2026-03-16&to=2026-03-22", "next"), {
    kind: "preset",
    key: "7",
  })
  assert.deepEqual(step("", "back"), range("2026-01-29", "2026-02-27"))
  assert.deepEqual(
    step("from=2026-03-20&to=2026-03-25", "next"),
    range("2026-03-24", "2026-03-29"),
    "six days that stop at today"
  )
  assert.deepEqual(
    step("from=2026-03-25&to=2026-04-02", "back"),
    range("2026-03-16", "2026-03-24"),
    "nine days across the change to summer time"
  )
  assert.equal(step("days=24h", "back"), null, "counted by the hour")
  assert.equal(step("days=24h", "next"), null)
})

test("one hour of a day is a period of its own, by the minute", () => {
  const read = (search: string) =>
    readPeriod(new URLSearchParams(search), "2026-03-29", "30")
  const hour = read("from=2026-03-29&to=2026-03-29&hour=14")
  assert.equal(hour.kind, "hour")
  assert.equal(hour.kind === "hour" && hour.hour, 14)
  assert.equal(hour.from, "2026-03-29")
  assert.equal(hour.before, "the hour before")
  assert.deepEqual(unitsFor(hour), ["minute"])
  assert.equal(read("from=2026-03-28&to=2026-03-29&hour=14").kind, "range")
  assert.equal(read("from=2026-03-29&to=2026-03-29&hour=24").kind, "range")
})

test("an hour steps to the one before or after, also where the clock changes", () => {
  const tz = process.env.TZ
  process.env.TZ = "Europe/Zurich"
  try {
    const now = new Date("2026-10-25T10:30:00")
    const step = (day: string, hour: number, way: "back" | "next") =>
      stepPeriod(
        readPeriod(
          new URLSearchParams(`from=${day}&to=${day}&hour=${hour}`),
          "2026-10-25",
          "30"
        ),
        "2026-10-25",
        way,
        now
      )
    const at = (day: string, hour: number) => ({ kind: "hour", day, hour })
    assert.deepEqual(step("2026-10-25", 0, "back"), at("2026-10-24", 23))
    assert.deepEqual(step("2026-10-24", 23, "next"), at("2026-10-25", 0))
    assert.equal(step("2026-10-25", 10, "next"), null, "11:00 has not begun")
    assert.deepEqual(step("2026-10-25", 2, "next"), at("2026-10-25", 3))
    assert.deepEqual(step("2026-10-25", 3, "back"), at("2026-10-25", 2))
    assert.deepEqual(step("2026-10-25", 2, "back"), at("2026-10-25", 1))
    assert.deepEqual(step("2026-03-29", 1, "next"), at("2026-03-29", 3))
    assert.deepEqual(step("2026-03-29", 3, "back"), at("2026-03-29", 1))
  } finally {
    if (tz === undefined) delete process.env.TZ
    else process.env.TZ = tz
  }
})

test("a point of the chart opens its hour, day, week or month", () => {
  const now = new Date("2026-03-29T10:30:00")
  const period = { from: "2026-02-10", to: "2026-03-29" }
  const open = (start: string, unit: Unit) =>
    pointPeriod(start, unit, period, now)
  const range = (from: string, to: string) => ({ kind: "range", from, to })
  assert.deepEqual(open("2026-03-29T10:00:00", "hour"), {
    kind: "hour",
    day: "2026-03-29",
    hour: 10,
  })
  assert.equal(open("2026-03-29T11:00:00", "hour"), null, "not begun")
  assert.equal(open("2026-03-29T10:15:00", "minute"), null)
  assert.deepEqual(
    open("2026-03-02T00:00:00", "day"),
    range("2026-03-02", "2026-03-02")
  )
  assert.deepEqual(
    open("2026-02-09T00:00:00", "week"),
    range("2026-02-10", "2026-02-15"),
    "cut to the first day of the period"
  )
  assert.deepEqual(
    open("2026-03-23T00:00:00", "week"),
    range("2026-03-23", "2026-03-29"),
    "and to its last"
  )
  assert.deepEqual(
    open("2026-02-01T00:00:00", "month"),
    range("2026-02-10", "2026-02-28")
  )
  assert.deepEqual(
    open("2026-03-01T00:00:00", "month"),
    range("2026-03-01", "2026-03-29")
  )
})

test("a click shows a point below, and a second click the whole period", () => {
  assert.equal(focusAfter(null, "a"), "a")
  assert.equal(focusAfter("a", "b"), "b")
  assert.equal(focusAfter("b", "b"), null)
})

test("the point shown below is read from the address, and only within the period", () => {
  const today = "2026-03-29"
  const period = readPeriod(new URLSearchParams("days=30"), today, "30")
  const focus = (at: string | null) => {
    const f = readFocus(at, period, today, "30")
    return f && [f.kind, f.from, f.to, f.kind === "hour" ? f.hour : null]
  }
  assert.deepEqual(focus("2026-03-10"), [
    "range",
    "2026-03-10",
    "2026-03-10",
    null,
  ])
  assert.deepEqual(focus("2026-03-09..2026-03-15"), [
    "range",
    "2026-03-09",
    "2026-03-15",
    null,
  ])
  assert.deepEqual(focus("2026-03-10T07"), [
    "hour",
    "2026-03-10",
    "2026-03-10",
    7,
  ])
  assert.equal(focus(null), null)
  assert.equal(focus("yesterday"), null)
  assert.equal(focus("2026-03-10T24"), null)
  assert.equal(focus("2025-01-01"), null)
  assert.equal(focus("2026-02-01..2026-03-10"), null)

  for (const at of ["2026-03-10", "2026-03-09..2026-03-15", "2026-03-10T07"]) {
    assert.equal(periodKey(readFocus(at, period, today, "30")!), at)
  }
  assert.equal(
    stepKey({ kind: "range", from: "2026-03-10", to: "2026-03-10" }),
    "2026-03-10"
  )
  assert.equal(
    stepKey({ kind: "hour", day: "2026-03-10", hour: 7 }),
    "2026-03-10T07"
  )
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
  walk(nextAnswer<string>, firstAnswer<string>(null), events)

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
  assert.deepEqual(last, { state: "switching", url: "c", data: "A", asked: 3 })
  assert.equal(openAnswer(last), undefined) // A answers another question.
})

test("answer: asked again after a change, the answer stays until the new one", () => {
  const { names, last } = panel(
    { type: "ask", url: "a" },
    { type: "loaded", url: "a", data: "A" },
    { type: "retry" },
    { type: "retry" } // One more change: the request on its way may miss it.
  )
  assert.deepEqual(names, ["loading", "shown", "refreshing", "refreshing"])
  assert.equal(last.asked, 3)
  assert.equal(openAnswer(last), "A")
  const next = (event: AnswerEvent<string>) => nextAnswer(last, event).state
  assert.equal(next({ type: "loaded", url: "a", data: "new" }), "shown")
  assert.equal(next({ type: "failed", url: "a", message: "No." }), "failed")
  assert.equal(next({ type: "ask", url: "b" }), "switching")
  assert.equal(next({ type: "ask", url: null }), "idle")
})

test("answer: each request counts once, and an answer never does", () => {
  const asked = [
    ...["a", "b"].map((url) => ({ type: "ask", url }) as const),
    { type: "failed", url: "b", message: "No answer." } as const,
    { type: "retry" } as const,
  ].map((_, i, all) => panel(...all.slice(0, i + 1)).last.asked)
  assert.deepEqual(asked, [1, 2, 2, 3])
  assert.equal(firstAnswer("a").asked, 1)
})

const refreshed = (...events: RefreshEvent[]) =>
  walk(nextRefresh, { state: "asking", asked: 1 }, events)

test("refresh: a minute after each answer, and in a hidden tab once it is seen", () => {
  const due = (hidden: boolean) => ({ type: "due", hidden }) as const
  const { names, last } = refreshed(
    { type: "seen" }, // Nothing waits for it.
    { type: "answered" },
    due(false),
    { type: "answered" },
    due(true),
    due(false), // Late.
    { type: "seen" }
  )
  assert.deepEqual(names, [
    "asking",
    "resting",
    "asking",
    "resting",
    "away",
    "away",
    "asking",
  ])
  assert.equal(last.asked, 3)
})

test("refresh: asking again sends a request from every state", () => {
  const ask: RefreshEvent = { type: "ask" }
  const answered: RefreshEvent = { type: "answered" }
  const away: RefreshEvent = { type: "due", hidden: true }
  for (const before of [[], [answered], [answered, away]])
    assert.deepEqual(refreshed(...before, ask).last, {
      state: "asking",
      asked: 2,
    })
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

test("parts are hidden and shown again", () => {
  assert.deepEqual([...hiddenIn("")], [])
  const one = toggled("", "speed")
  assert.equal(one, "speed")
  assert.equal(toggled(one, "chart"), "chart,speed", "in the usual order")
  assert.equal(toggled("chart,speed", "speed"), "chart")
  assert.equal(toggled("gone,speed", "speed"), "", "unknown names go")
  assert.ok(hiddenIn("chart,gone").has("chart"))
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

test("palette: opening starts empty, typing stays while open, closing forgets it", () => {
  const { names, last } = walk<PaletteState, Parameters<typeof nextPalette>[1]>(
    nextPalette,
    { state: "closed" },
    [
      { type: "type", search: "ignored" },
      { type: "open" },
      { type: "type", search: "fire" },
      { type: "close" },
      { type: "type", search: "ignored" },
      { type: "open" },
    ]
  )
  assert.deepEqual(names, [
    "closed",
    "open",
    "open",
    "closed",
    "closed",
    "open",
  ])
  assert.deepEqual(last, { state: "open", search: "" })
})

test("copy: two seconds clear a copy, but never a failure", () => {
  assert.equal(nextCopy({ state: "idle" }, { type: "reset" }).state, "idle")
  const copied = nextCopy({ state: "idle" }, { type: "copied" })
  assert.equal(copied.state, "copied")
  assert.equal(nextCopy(copied, { type: "reset" }).state, "idle")
  const failed = nextCopy(copied, { type: "failed" })
  assert.equal(failed.state, "failed")
  assert.equal(nextCopy(failed, { type: "reset" }).state, "failed")
  assert.equal(nextCopy(failed, { type: "copied" }).state, "copied")
})

test("open row: one row at a time, and the same row closes it", () => {
  const { names, last } = walk<
    ReturnType<typeof nextOpenRow>,
    Parameters<typeof nextOpenRow>[1]
  >(nextOpenRow, { state: "closed" }, [
    { type: "close" },
    { type: "toggle", id: "a" },
    { type: "toggle", id: "b" },
    { type: "toggle", id: "b" },
    { type: "toggle", id: "a" },
  ])
  assert.deepEqual(names, ["closed", "open", "open", "closed", "open"])
  assert.equal(rowIsOpen(last, "a"), true)
  assert.equal(rowIsOpen(last, "b"), false)
})

test("recovery codes: shown once, replaced on a new set, hidden by the button", () => {
  const shown = nextRecovery(
    { state: "hidden" },
    {
      type: "show",
      codes: ["a"],
    }
  )
  assert.deepEqual(shown, { state: "shown", codes: ["a"] })
  const replaced = nextRecovery(shown, { type: "show", codes: ["b", "c"] })
  assert.deepEqual(replaced, { state: "shown", codes: ["b", "c"] })
  assert.equal(nextRecovery(replaced, { type: "hide" }).state, "hidden")
})

test("search console key: one change at a time, late answers change nothing", () => {
  const start: KeyChange = { state: "none" }
  const sending = nextKeyChange(start, { type: "send" })
  assert.equal(sending.state, "sending")
  assert.equal(nextKeyChange(sending, { type: "send" }), sending)
  const add: KeyChangeEvent = {
    type: "added",
    account: "a@example.com",
    sites: ["a.com"],
  }
  assert.equal(nextKeyChange(sending, add), sending)
  const added = nextKeyChange(start, add)
  assert.deepEqual(added, {
    state: "added",
    account: "a@example.com",
    sites: ["a.com"],
  })
  assert.equal(nextKeyChange(added, { type: "cleared" }), added)
  const failed = nextKeyChange(sending, {
    type: "failed",
    message: "No answer.",
  })
  assert.equal(failed.state, "failed")
  assert.equal(nextKeyChange(failed, { type: "send" }).state, "sending")
  assert.equal(nextKeyChange(start, { type: "cleared" }), start)
  const events: KeyChangeEvent[] = [{ type: "send" }, { type: "cleared" }]
  assert.equal(walk(nextKeyChange, start, events).last.state, "none")
})

test("ignore addresses: one save at a time, a failure is replaced on retry", () => {
  const start: IgnoreChange = { state: "none" }
  const sending = nextIgnoreChange(start, { type: "send" })
  assert.equal(sending.state, "sending")
  assert.equal(nextIgnoreChange(sending, { type: "send" }), sending)
  const failed = nextIgnoreChange(sending, {
    type: "failed",
    message: "No answer.",
  })
  assert.equal(failed.state, "failed")
  assert.equal(nextIgnoreChange(failed, { type: "saved" }), failed)
  assert.equal(nextIgnoreChange(failed, { type: "send" }).state, "sending")
  assert.equal(nextIgnoreChange(sending, { type: "saved" }).state, "none")
  const events: IgnoreChangeEvent[] = [{ type: "send" }, { type: "saved" }]
  assert.equal(walk(nextIgnoreChange, start, events).last.state, "none")
})

test("chart: empty keeps the chosen form, and data brings it back", () => {
  const empty: Chart = chartOf(false)
  assert.deepEqual(empty, { state: "empty", form: "chart" })
  const table = nextChart(empty, { type: "toggle" })
  assert.deepEqual(table, { state: "empty", form: "table" })
  assert.equal(nextChart(table, { type: "measured", measured: false }), table)
  const shown = nextChart(table, { type: "measured", measured: true })
  assert.equal(shown.state, "table")
  assert.equal(nextChart(shown, { type: "toggle" }).state, "chart")
  const gone = nextChart(shown, { type: "measured", measured: false })
  assert.deepEqual(gone, { state: "empty", form: "table" })
  assert.equal(
    nextChart(chartOf(true), { type: "measured", measured: true }).state,
    "chart"
  )
})

test("search terms: not connected wins over no terms", () => {
  assert.deepEqual(termsContentOf({ connected: false, terms: [{}] }), {
    state: "notConnected",
  })
  assert.deepEqual(termsContentOf({ connected: true, terms: [] }), {
    state: "nothing",
  })
  assert.deepEqual(termsContentOf({ connected: true, terms: [{}] }), {
    state: "terms",
  })
})

test("first days: choosing freezes the newest pages, span survives a choice", () => {
  const newest = ["/a", "/b", null, null, null]
  const start: Compare = { state: "newest", span: 30 }
  assert.deepEqual(placesOf(start, newest), newest)
  const wider = nextCompare(start, { type: "span", days: 90 })
  assert.deepEqual(wider, { state: "newest", span: 90 })
  assert.equal(nextCompare(wider, { type: "span", days: 90 }), wider)
  const added = nextCompare(wider, {
    type: "place",
    index: 2,
    path: "/c",
    newest,
  })
  assert.equal(added.state, "chosen")
  assert.deepEqual(placesOf(added, newest), ["/a", "/b", "/c", null, null])
  assert.equal(added.span, 90)
  const removed = nextCompare(added, {
    type: "place",
    index: 0,
    path: null,
    newest,
  })
  assert.deepEqual(placesOf(removed, newest), [null, "/b", "/c", null, null])
  assert.equal(
    nextCompare(removed, { type: "place", index: 9, path: "/x", newest }),
    removed
  )
})

test("screen: settings only for the owner, and only by name", () => {
  assert.deepEqual(screenOf("", true), { state: "dashboard" })
  assert.deepEqual(screenOf("?screen=settings", true), { state: "settings" })
  assert.deepEqual(screenOf("?screen=settings", false), { state: "dashboard" })
  assert.deepEqual(screenOf("?screen=other", true), { state: "dashboard" })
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
      [...code.matchAll(/\bstate:\s*"(\w+)"/g)].map((m) => m[1])
    )
    assert.ok(states.size > 1, `no states found in ${file}`)
    for (const s of states)
      assert.match(section, new RegExp(`\\b${s}\\b`), `${file}: ${s}`)
  }
})

test("pages sort by views or visitors and keep 100", () => {
  const page = (value: string, visitors: number, views: number): Row => ({
    value,
    visitors,
    previous: 0,
    views,
  })
  // As the server sends them: by visitors, then by address.
  const rows = [
    ...Array.from({ length: 100 }, (_, i) =>
      page(`/p${String(i).padStart(3, "0")}`, 2, 2)
    ),
    page("/many", 1, 50),
  ]
  assert.equal(pagesBy(rows, "visitors").length, 100)
  assert.ok(!pagesBy(rows, "visitors").some((r) => r.value === "/many"))
  const byViews = pagesBy(rows, "views")
  assert.equal(byViews.length, 100)
  assert.equal(byViews[0].value, "/many")
  assert.equal(byViews[1].value, "/p000")
  assert.equal(byViews[99].value, "/p098")
})
