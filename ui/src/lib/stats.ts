export type Totals = {
  visitors: number
  views: number
  bounce: number | null
  seconds: number | null
  finished: number | null
}
export type Point = Totals & { start: string; converted: number }
export type Row = {
  value: string
  title?: string
  visitors: number
  previous: number
  views: number
  seconds?: number
  finished?: number
  converted?: number
  lcp?: number
}
export type Goal = {
  id: string
  name: string
  kind: "event" | "page"
  pattern: string
  visitors: number
  previous: number
}
export type Note = { id: string; day: string; text: string }
export type Pace = {
  views: number
  lcp: number | null
  inp: number | null
  cls: number | null
  ttfb: number | null
  load: number | null
}
export type Unit = "hour" | "day" | "week" | "month"
export type Stats = {
  hasData: boolean
  unit: Unit
  totals: Totals
  previous: Totals
  series: Point[]
  // Details, such as the regions of a country, only come with their filter.
  breakdowns: Record<Exclude<Dimension, Detail>, Row[]> &
    Partial<Record<Detail | Field, Row[]>>
  goals: Goal[]
  goal: string // The one that converted is about; empty without goals.
  notes: Note[]
  hours: number[][] | null // Monday first; null for less than a week.
  pace: Pace
  prevPace: Pace
  depth: { percent: number; share: number }[] | null // Only of one page.
}

// Sentences are in English, so dates are too; the region follows the browser.
export const locale = navigator.language.startsWith("en")
  ? navigator.language
  : "en-GB"

const whole = new Intl.NumberFormat(locale)
const short = new Intl.NumberFormat(locale, {
  notation: "compact",
  maximumFractionDigits: 1,
})
export const count = (n: number) => whole.format(n)
export const compact = (n: number) => (n < 10_000 ? count(n) : short.format(n))
export const percent = (v: number) => Math.round(v * 100) + "%"
// Shares that can be small, such as of visitors who sign up.
export const share = (n: number, of: number) => {
  const p = of ? (n / of) * 100 : 0
  if (p > 0 && p < 0.1) return "<0.1%"
  return (p > 0 && p < 10 ? p.toFixed(1) : Math.round(p)) + "%"
}
export const duration = (v: number) => {
  const s = Math.round(v)
  if (s < 60) return `${s}s`
  return s % 60 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${s / 60}m`
}

export function change(now: number, before: number) {
  if (!before) return now ? "new" : ""
  const p = Math.round(((now - before) / before) * 100)
  return p === 0 ? "0%" : `${p > 0 ? "+" : "−"}${count(Math.abs(p))}%`
}

const names = (type: "region" | "language") => {
  const d = new Intl.DisplayNames(locale, { type, fallback: "code" })
  return (v: string) => {
    try {
      return d.of(v) ?? v
    } catch {
      return v
    }
  }
}

export const dimensions = {
  page: { label: "Page" },
  channel: { label: "Channel", empty: "Direct or unknown" },
  source: { label: "Source", empty: "Direct or unknown" },
  ref: { label: "Referring page" },
  campaign: { label: "Campaign" },
  entry: { label: "Entry page" },
  event: { label: "Event" },
  detail: { label: "Detail" },
  country: { label: "Country", format: names("region") },
  region: { label: "Region" },
  lang: { label: "Language", format: names("language") },
  device: { label: "Device" },
  browser: { label: "Browser" },
  browserVersion: { label: "Browser version" },
  os: { label: "System" },
  osVersion: { label: "System version" },
} satisfies Record<
  string,
  { label: string; empty?: string; format?: (v: string) => string }
>
export type Dimension = keyof typeof dimensions
export const dimensionKeys = Object.keys(dimensions) as Dimension[]

// What opens up within one country, browser, system or event.
export const details = {
  country: "region",
  browser: "browserVersion",
  os: "osVersion",
  event: "detail",
} as const satisfies Partial<Record<Dimension, Dimension>>
export type Detail = (typeof details)[keyof typeof details]
export const detailOf = (key: FilterKey): Detail | undefined =>
  key in details ? details[key as keyof typeof details] : undefined

// What the site says about its pages, such as field.author.
export type Field = `field.${string}`
export const isField = (key: string): key is Field => key.startsWith("field.")
export const fieldsOf = (stats: Stats) =>
  Object.keys(stats.breakdowns).filter(isField).sort()

// A view can also be narrowed to the pages that contain a text.
export type FilterKey = Dimension | Field | "search"
export type Filter = [FilterKey, string]
export const filterKeys: FilterKey[] = [...dimensionKeys, "search"]
export const filterLabel = (key: FilterKey) => {
  if (key === "search") return "Pages containing"
  if (!isField(key)) return dimensions[key].label
  const name = key.slice("field.".length).replace(/[-_]+/g, " ").trim()
  return name.charAt(0).toUpperCase() + name.slice(1)
}

// The name of a value in a list or filter. A version needs its browser or
// system, a region the name the server knows.
export function nameOf(
  key: FilterKey,
  value: string,
  filters: Filter[],
  rows?: Row[]
) {
  if (key === "search" || isField(key)) return value
  const within = filters.find(([k]) => detailOf(k) === key)?.[1]
  switch (key) {
    case "region":
      return rows?.find((r) => r.value === value)?.title ?? display(key, value)
    case "browserVersion":
    case "osVersion":
      return value && within ? `${within} ${value}` : display(key, value)
    default:
      return display(key, value)
  }
}

export function display(dim: Dimension, value: string) {
  const d: { label: string; empty?: string; format?: (v: string) => string } =
    dimensions[dim]
  return value === "" ? (d.empty ?? "Unknown") : (d.format?.(value) ?? value)
}

export type MetricKey = keyof Totals | "converted"
export type Metric = {
  key: MetricKey
  label: string
  hint: string
  format: (v: number) => string
}
export const metrics: (Metric & { key: keyof Totals })[] = [
  {
    key: "visitors",
    label: "Visitors",
    hint: "Distinct people per day. Someone who returns the next day counts again.",
    format: count,
  },
  {
    key: "views",
    label: "Views",
    hint: "Pages opened, including repeat views.",
    format: count,
  },
  {
    key: "seconds",
    label: "Reading time",
    hint: "The median time a page was visible, without idle time.",
    format: duration,
  },
  {
    key: "finished",
    label: "Finished",
    hint: "Views where 90% of the article was on screen and the reader stayed at least 10 seconds.",
    format: percent,
  },
  {
    key: "bounce",
    label: "One page only",
    hint: "Visitors who opened one page and did nothing else.",
    format: percent,
  },
]

export const ymd = (d: Date) =>
  [
    d.getFullYear(),
    String(d.getMonth() + 1).padStart(2, "0"),
    String(d.getDate()).padStart(2, "0"),
  ].join("-")
// Without a time, Date reads the string as UTC and can land on the day before.
export const parseDay = (s: string) => new Date(s + "T00:00:00")
// Years other than this one are named.
const yearIfOther = (d: Date) =>
  d.getFullYear() === new Date().getFullYear() ? undefined : "numeric"
export const dayMonth = (d: Date) =>
  d.toLocaleDateString(locale, {
    day: "numeric",
    month: "long",
    year: yearIfOther(d),
  })

// The key stands in the address bar and in the server's settings.
export const presets = [
  { key: "1", days: 1, label: "Today" },
  { key: "24h", days: 2, label: "Last 24 hours" }, // Touches two days.
  { key: "7", days: 7, label: "Last 7 days" },
  { key: "30", days: 30, label: "Last 30 days" },
  { key: "90", days: 90, label: "Last 90 days" },
  { key: "365", days: 365, label: "Last 12 months" },
] as const
export type PresetKey = (typeof presets)[number]["key"]

export type Period = (
  | { kind: "preset"; key: PresetKey } // Moves with the clock.
  | { kind: "range" } // Fixed days.
) & {
  from: string
  to: string
  label: string
  phrase: string // Continues "4,318 visitors …".
  before: string // Continues "34% more than …".
}

const isDay = (s: string | null): s is string =>
  !!s && /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(parseDay(s).getTime())

// Without a period in the address, the one from the settings.
export function readPeriod(
  q: URLSearchParams,
  today: string,
  usual: PresetKey
): Period {
  const a = q.get("from")
  const b = q.get("to")
  if (isDay(a) && isDay(b)) {
    const [from, to] = a <= b ? [a, b] : [b, a]
    const start = parseDay(from)
    const end = parseDay(to)
    const days = Math.round((end.getTime() - start.getTime()) / 86_400_000) + 1
    const fmt = new Intl.DateTimeFormat(locale, {
      day: "numeric",
      month: "short",
      year: yearIfOther(start),
    })
    return {
      kind: "range",
      from,
      to,
      label: days === 1 ? fmt.format(start) : fmt.formatRange(start, end),
      phrase:
        days === 1
          ? `on ${dayMonth(start)}`
          : `from ${dayMonth(start)} to ${dayMonth(end)}`,
      before: days === 1 ? "the day before" : `the ${days} days before`,
    }
  }
  const find = (key: string | null) => presets.find((p) => p.key === key)
  const { key, days, label } = find(q.get("days")) ?? find(usual) ?? presets[3]
  const from = parseDay(today)
  from.setDate(from.getDate() - days + 1)
  return {
    kind: "preset",
    key,
    label,
    from: ymd(from),
    to: today,
    phrase: key === "1" ? "today" : `in the ${label.toLowerCase()}`,
    before: beforePreset(key),
  }
}

function beforePreset(key: PresetKey) {
  switch (key) {
    case "1":
      return "yesterday by this time"
    case "24h":
      return "the 24 hours before"
    case "365":
      return "the year before"
    case "7":
    case "30":
    case "90":
      return `the ${key} days before`
  }
}

const daysPer: Record<Unit, number> = {
  hour: 1 / 24,
  day: 1,
  week: 7,
  month: 30,
}
const unitKeys = Object.keys(daysPer) as Unit[]

// The units that give a chart between two and 800 points, the server's limit.
export function unitsFor(
  period: Pick<Period, "from" | "to"> & { key?: PresetKey }
): Unit[] {
  if (period.key === "24h") return ["hour"]
  const { from, to } = period
  const ms = parseDay(to).getTime() - parseDay(from).getTime()
  const days = Math.round(ms / 86_400_000) + 1
  return unitKeys.filter((u) => {
    const points = days / daysPer[u]
    return points >= 2 && points <= 800
  })
}

export function pointLabel(start: string, unit: Unit, long: boolean) {
  const d = new Date(start)
  const month = long ? "long" : "short"
  switch (unit) {
    case "hour":
      return d.toLocaleString(locale, {
        hour: "2-digit",
        minute: "2-digit",
        ...(long && { weekday: "long" }),
      })
    case "day":
      return d.toLocaleDateString(locale, {
        day: "numeric",
        month,
        ...(long && { weekday: "long" }),
      })
    case "week": {
      const s = d.toLocaleDateString(locale, { day: "numeric", month })
      return long ? `Week of ${s}` : s
    }
    case "month":
      return d.toLocaleDateString(locale, {
        month,
        year: long ? "numeric" : "2-digit",
      })
  }
}

// An error whose text is for the person who looks.
export class Told extends Error {}

export class HTTPError extends Told {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request(url: string, init: RequestInit) {
  const r = await fetch(url, init)
  if (!r.ok) throw new HTTPError(r.status, (await r.text()).trim())
  return r
}

export async function get<T>(url: string, signal?: AbortSignal): Promise<T> {
  return (await request(url, { signal })).json()
}

export const post = (url: string, body?: string) =>
  request(url, { method: "POST", body })

// Why a request failed, as a sentence.
export const reason = (e: unknown) =>
  e instanceof Told && e.message
    ? e.message
    : "The server did not answer. Check that GoCounter is running."
