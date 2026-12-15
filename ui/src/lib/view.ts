import { useMemo, useSyncExternalStore } from "react"
import {
  dimensionKeys,
  readPeriod,
  ymd,
  type Dimension,
  type Period,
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
  filters: [Dimension, string][]
  setSite: (site: string) => void
  setDays: (days: number) => void
  setDates: (from: string, to: string) => void
  setFilter: (dim: Dimension, value: string) => void
  removeFilter: (dim: Dimension) => void
  clearFilters: () => void
}

function go(edit: (q: URLSearchParams) => void) {
  const q = new URLSearchParams(location.search)
  edit(q)
  history.pushState(null, "", "?" + q)
  dispatchEvent(new Event(changed))
}

// The address of this view with some parameters replaced, for real links.
export function hrefWith(params: Record<string, string>) {
  const q = new URLSearchParams(location.search)
  if ("from" in params) dropPeriod(q)
  for (const [k, v] of Object.entries(params)) q.set(k, v)
  return "?" + q
}

const dropFilters = (q: URLSearchParams) =>
  dimensionKeys.forEach((d) => q.delete("f." + d))

const dropPeriod = (q: URLSearchParams) =>
  ["days", "from", "to"].forEach((k) => q.delete(k))

const actions = {
  setSite: (site: string) =>
    go((q) => {
      dropFilters(q)
      q.set("site", site)
    }),
  setDays: (days: number) =>
    go((q) => {
      dropPeriod(q)
      q.set("days", String(days))
    }),
  setDates: (from: string, to: string) =>
    go((q) => {
      dropPeriod(q)
      q.set("from", from)
      q.set("to", to)
    }),
  setFilter: (dim: Dimension, value: string) => {
    go((q) => q.set("f." + dim, value))
    scrollTo({ top: 0 })
  },
  removeFilter: (dim: Dimension) => go((q) => q.delete("f." + dim)),
  clearFilters: () => go(dropFilters),
}

export function useView(sites: string[]): View {
  const search = useSyncExternalStore(subscribe, () => location.search)
  // Checked on every render, so a page left open overnight moves on with the day.
  const today = useSyncExternalStore(subscribe, () => ymd(new Date()))
  return useMemo(() => {
    const q = new URLSearchParams(search)
    const site = q.get("site")
    return {
      site: site && sites.includes(site) ? site : sites[0],
      period: readPeriod(q, today),
      filters: dimensionKeys.flatMap((d): [Dimension, string][] => {
        const v = q.get("f." + d)
        return v === null ? [] : [[d, v]]
      }),
      ...actions,
    }
  }, [search, sites, today])
}

export function statsURL(view: View) {
  const q = new URLSearchParams({
    site: view.site,
    from: view.period.from,
    to: view.period.to,
    tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
  })
  for (const [dim, value] of view.filters) q.set("f." + dim, value)
  return "/api/stats?" + q
}
