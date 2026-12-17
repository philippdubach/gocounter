import { useMemo, useSyncExternalStore } from "react"
import {
  detailOf,
  filterKeys,
  isField,
  readPeriod,
  ymd,
  type Filter,
  type FilterKey,
  type Period,
  type PresetKey,
  type Unit,
} from "./stats"

// The address bar holds the whole view: site, period and filters. A view can be
// bookmarked, and the back button undoes a filter.
const changed = "gocounter:view"

function subscribe(fn: () => void) {
  addEventListener("popstate", fn)
  addEventListener(changed, fn)
  return () => {
    removeEventListener("popstate", fn)
    removeEventListener(changed, fn)
  }
}

export type View = {
  site: string
  period: Period
  unit: string | null // Of the chart; without one the server chooses.
  goal: string | null // Its id; without one the server takes the first.
  filters: Filter[]
  home: () => void
  setSite: (site: string) => void
  setPreset: (key: PresetKey) => void
  clearPeriod: () => void // Back to the one from the settings.
  setDates: (from: string, to: string) => void
  setUnit: (unit: Unit) => void
  setGoal: (id: string) => void
  setFilter: (key: FilterKey, value: string) => void
  removeFilter: (key: FilterKey) => void
  clearFilters: () => void
}

const addressOf = (q: URLSearchParams) => (q.size ? "?" + q : "/")

function go(edit: (q: URLSearchParams) => void) {
  const q = new URLSearchParams(location.search)
  edit(q)
  // Going where one is already needs no step for the back button.
  if (q.toString() !== new URLSearchParams(location.search).toString())
    history.pushState(null, "", addressOf(q))
  dispatchEvent(new Event(changed))
}

// The address of this view with some parameters replaced, for real links.
export function hrefWith(params: Record<string, string>) {
  const q = new URLSearchParams(location.search)
  if ("from" in params) dropPeriod(q)
  for (const [k, v] of Object.entries(params)) q.set(k, v)
  return "?" + q
}

// The view that opens without any choice, of the same site.
const dropAll = (q: URLSearchParams) =>
  [...q.keys()].filter((k) => k !== "site").forEach((k) => q.delete(k))

export function homeHref() {
  const q = new URLSearchParams(location.search)
  dropAll(q)
  return addressOf(q)
}

const dropFilters = (q: URLSearchParams) =>
  [...q.keys()].filter((k) => k.startsWith("f.")).forEach((k) => q.delete(k))

const dropPeriod = (q: URLSearchParams) =>
  // The unit was chosen for the old period.
  ["days", "from", "to", "unit"].forEach((k) => q.delete(k))

const actions = {
  home: () => {
    go(dropAll)
    scrollTo({ top: 0 })
  },
  setSite: (site: string) =>
    go((q) => {
      dropFilters(q)
      q.delete("goal")
      q.set("site", site)
    }),
  setPreset: (key: PresetKey) =>
    go((q) => {
      dropPeriod(q)
      q.set("days", key)
    }),
  clearPeriod: () => go(dropPeriod),
  setDates: (from: string, to: string) =>
    go((q) => {
      dropPeriod(q)
      q.set("from", from)
      q.set("to", to)
    }),
  setUnit: (unit: Unit) => go((q) => q.set("unit", unit)),
  setGoal: (id: string) => go((q) => q.set("goal", id)),
  setFilter: (key: FilterKey, value: string) => {
    go((q) => {
      q.set("f." + key, value)
      q.delete("f." + detailOf(key)) // It was about the old value.
    })
    scrollTo({ top: 0 })
  },
  removeFilter: (key: FilterKey) =>
    go((q) => {
      q.delete("f." + key)
      q.delete("f." + detailOf(key)) // A region means little without its country.
    }),
  clearFilters: () => go(dropFilters),
}

export function useView(sites: string[], usual: PresetKey): View {
  const search = useSyncExternalStore(subscribe, () => location.search)
  // Checked on every render, so a page left open overnight moves on with the day.
  const today = useSyncExternalStore(subscribe, () => ymd(new Date()))
  return useMemo(() => {
    const q = new URLSearchParams(search)
    const site = q.get("site")
    return {
      site: site && sites.includes(site) ? site : sites[0],
      period: readPeriod(q, today, usual),
      unit: q.get("unit"),
      goal: q.get("goal"),
      filters: [
        ...filterKeys,
        ...new Set([...q.keys()].map((k) => k.slice(2)).filter(isField)),
      ].flatMap((k): Filter[] => {
        const v = q.get("f." + k)
        return v === null ? [] : [[k, v]]
      }),
      ...actions,
    }
  }, [search, sites, today, usual])
}

export function statsURL(view: View) {
  const q = new URLSearchParams({
    site: view.site,
    tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
  })
  const { period } = view
  if (period.kind === "preset" && period.key === "24h") q.set("hours", "24")
  else {
    q.set("from", period.from)
    q.set("to", period.to)
  }
  if (view.unit) q.set("unit", view.unit)
  if (view.goal) q.set("goal", view.goal)
  for (const [dim, value] of view.filters) q.set("f." + dim, value)
  return "/api/stats?" + q
}
