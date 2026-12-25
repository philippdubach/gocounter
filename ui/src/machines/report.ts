// What the dashboard shows while views load, refresh and fail.
//
//   loading    nothing to show yet
//   shown      the numbers of the open view
//   switching  another view loads; the last numbers stay on screen, dimmed
//   stale      a refresh failed; the numbers stay, with a note
//   retrying   the same, while the refresh is tried again
//   failed     the open view could not load
//
//   loading, switching ──loaded──▶ shown      ──failed──▶ failed
//   shown              ──failed──▶ stale ◀──failed── retrying
//   stale              ──retry───▶ retrying   ──loaded──▶ shown
//   failed             ──retry───▶ loading
//   any                ──open────▶ shown for a view seen a moment ago,
//                                  or switching, or loading
//
// url names the view an answer belongs to. Answers for another view are ignored.
//
// seen holds the last answers, newest first. Such a view shows at once, while
// the same request as always brings its new numbers. An edit empties the list,
// because it may have changed any of them.
import type { Stats } from "@/lib/stats"
import type { View } from "@/lib/view"

export type Loaded = { url: string; view: View; stats: Stats; at: number }

const seenAtMost = 10
const seenFor = 5 * 60_000

export type Report = { seen: Loaded[] } & (
  | { state: "loading"; url: string }
  | { state: "shown"; url: string; last: Loaded }
  | { state: "switching"; url: string; last: Loaded }
  | { state: "stale"; url: string; last: Loaded; message: string }
  | { state: "retrying"; url: string; last: Loaded; message: string }
  | { state: "failed"; url: string; last?: Loaded; message: string }
)

export type ReportEvent =
  | { type: "open"; url: string }
  | { type: "loaded"; result: Loaded }
  | { type: "failed"; url: string; message: string }
  | { type: "retry" }
  | { type: "edited" }

export function nextReport(now: Report, event: ReportEvent): Report {
  switch (event.type) {
    case "open": {
      const { url } = event
      if (url === now.url) return now
      const { seen } = now
      const known = seen.find((s) => s.url === url)
      if (known) return { state: "shown", url, seen, last: known }
      if (!("last" in now) || !now.last) return { state: "loading", url, seen }
      return { state: "switching", url, seen, last: now.last }
    }
    case "loaded": {
      const { result } = event
      if (result.url !== now.url) return now
      const others = now.seen.filter(
        (s) => s.url !== result.url && s.at > result.at - seenFor
      )
      const seen = [result, ...others].slice(0, seenAtMost)
      return { state: "shown", url: now.url, seen, last: result }
    }
    case "failed": {
      const { url, message } = event
      const { seen } = now
      if (url !== now.url) return now
      switch (now.state) {
        case "shown":
        case "stale":
        case "retrying":
          return { state: "stale", url, seen, last: now.last, message }
        case "loading":
          return { state: "failed", url, seen, message }
        case "switching":
        case "failed":
          return { state: "failed", url, seen, last: now.last, message }
      }
    }
    // eslint-disable-next-line no-fallthrough -- every case above returns
    case "retry":
      if (now.state === "stale") return { ...now, state: "retrying" }
      if (now.state === "failed")
        return { state: "loading", url: now.url, seen: now.seen }
      return now
    case "edited":
      return { ...now, seen: [] }
  }
}

// What a loaded view has to say. The order matters: a site without any visit
// needs the script, whatever the filters are.
export type Content = "setup" | "noMatch" | "noVisits" | "report"

export function contentOf({
  stats,
  view,
}: {
  stats: Pick<Stats, "hasData"> & { totals: { visitors: number } }
  view: Pick<View, "filters">
}): Content {
  if (!stats.hasData) return "setup"
  if (stats.totals.visitors) return "report"
  return view.filters.length ? "noMatch" : "noVisits"
}
