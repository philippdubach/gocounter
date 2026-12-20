import { useMemo, useSyncExternalStore } from "react"
import { screenOf, type Screen } from "@/machines/screen"
import {
  detailOf,
  filterKeys,
  isField,
  readFocus,
  readPeriod,
  stepKey,
  ymd,
  type Filter,
  type FilterKey,
  type Period,
  type PresetKey,
  type Step,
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
  focus: Period | null // The part of it shown below the chart, from a point.
  today: string // Of the browser, as YYYY-MM-DD.
  unit: string | null // Of the chart; without one the server chooses.
  goal: string | null // Its id; without one the server takes the first.
  filters: Filter[]
  screen: Screen["state"] // Settings are for the owner only.
  home: () => void
  openSettings: (section?: string) => void
  closeSettings: () => void
  setSite: (site: string) => void
  setPreset: (key: PresetKey) => void
  clearPeriod: () => void // Back to the one from the settings.
  setDates: (from: string, to: string) => void
  setPeriod: (to: Step) => void
  setFocus: (to: Step | null) => void // null shows the whole period again.
  step: (to: Step) => void // To the period before or after.
  setUnit: (unit: Unit) => void
  setGoal: (id: string) => void
  setFilter: (key: FilterKey, value: string) => void
  removeFilter: (key: FilterKey) => void
  clearFilters: () => void
}

const addressOf = (q: URLSearchParams) => (q.size ? "?" + q : "/")

// A step that "replace"s leaves the back button where it was. hash names a
// part of the page to show.
function go(
  edit: (q: URLSearchParams) => void,
  step: "push" | "replace" = "push",
  hash = ""
) {
  const q = new URLSearchParams(location.search)
  const now = addressOf(q) + location.hash
  edit(q)
  const to = addressOf(q) + hash
  // Going where one is already needs no step.
  if (to !== now)
    if (step === "push") history.pushState(null, "", to)
    else history.replaceState(null, "", to)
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
  ["days", "from", "to", "hour", "unit", "at"].forEach((k) => q.delete(k))

function setStep(q: URLSearchParams, to: Step) {
  switch (to.kind) {
    case "preset":
      q.set("days", to.key)
      break
    case "range":
      q.set("from", to.from)
      q.set("to", to.to)
      break
    case "hour":
      q.set("from", to.day)
      q.set("to", to.day)
      q.set("hour", String(to.hour))
  }
}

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
  clearPeriod: () => go(dropPeriod, "replace"),
  openSettings: (section?: string) => {
    go((q) => q.set("screen", "settings"), "push", section && "#" + section)
    if (section) document.getElementById(section)?.scrollIntoView()
    else scrollTo({ top: 0 })
  },
  closeSettings: () => {
    go((q) => q.delete("screen"))
    scrollTo({ top: 0 })
  },
  setDates: (from: string, to: string) =>
    go((q) => {
      dropPeriod(q)
      q.set("from", from)
      q.set("to", to)
    }),
  // The chart picks its unit again for a period of its own.
  setPeriod: (to: Step) =>
    go((q) => {
      dropPeriod(q)
      setStep(q, to)
    }),
  // A period of the same length keeps the unit chosen for the last one.
  step: (to: Step) =>
    go((q) => {
      const unit = q.get("unit")
      dropPeriod(q)
      setStep(q, to)
      if (unit) q.set("unit", unit)
    }),
  setFocus: (to: Step | null) =>
    go((q) => (to ? q.set("at", stepKey(to)) : q.delete("at"))),
  // The points change, so none of them is chosen any more.
  setUnit: (unit: Unit) =>
    go((q) => {
      q.set("unit", unit)
      q.delete("at")
    }),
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

export function useView(
  sites: string[],
  usual: PresetKey,
  owner: boolean
): View {
  const search = useSyncExternalStore(subscribe, () => location.search)
  // Checked on every render, so a page left open overnight moves on with the day.
  const today = useSyncExternalStore(subscribe, () => ymd(new Date()))
  return useMemo(() => {
    const q = new URLSearchParams(search)
    const site = q.get("site")
    const period = readPeriod(q, today, usual)
    return {
      site: site && sites.includes(site) ? site : sites[0],
      period,
      focus: readFocus(q.get("at"), period, today, usual),
      today,
      unit: q.get("unit"),
      screen: screenOf(search, owner).state,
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
  }, [search, sites, today, usual, owner])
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
    if (period.kind === "hour") q.set("hour", String(period.hour))
  }
  if (view.unit) q.set("unit", view.unit)
  if (view.goal) q.set("goal", view.goal)
  for (const [dim, value] of view.filters) q.set("f." + dim, value)
  return "/api/stats?" + q
}
