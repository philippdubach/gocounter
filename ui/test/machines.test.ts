import assert from "node:assert/strict"
import test from "node:test"
import type { Stats } from "../src/lib/stats.ts"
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
const sites: SessionEvent = { type: "sites", sites: ["a.com"] }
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
