export type Totals = {
  visitors: number
  views: number
  bounce: number | null
  seconds: number | null
  finished: number | null
}
export type Point = Totals & { start: string }
export type Row = {
  value: string
  title?: string
  visitors: number
  previous: number
  views: number
  seconds?: number
  finished?: number
}
export type Unit = "hour" | "day" | "week" | "month"
export type Stats = {
  hasData: boolean
  unit: Unit
  totals: Totals
  previous: Totals
  series: Point[]
  breakdowns: Record<Dimension, Row[]>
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
  source: { label: "Source", empty: "Direct or unknown" },
  ref: { label: "Referring page" },
  campaign: { label: "Campaign" },
  entry: { label: "Entry page" },
  event: { label: "Event" },
  country: { label: "Country", format: names("region") },
  lang: { label: "Language", format: names("language") },
  device: { label: "Device" },
  browser: { label: "Browser" },
  os: { label: "System" },
} satisfies Record<
  string,
  { label: string; empty?: string; format?: (v: string) => string }
>
export type Dimension = keyof typeof dimensions
export const dimensionKeys = Object.keys(dimensions) as Dimension[]

export function display(dim: Dimension, value: string) {
  const d: { label: string; empty?: string; format?: (v: string) => string } =
    dimensions[dim]
  return value === "" ? (d.empty ?? "Unknown") : (d.format?.(value) ?? value)
}

export type MetricKey = keyof Totals
export const metrics: {
  key: MetricKey
  label: string
  hint: string
  format: (v: number) => string
}[] = [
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
export const dayMonth = (d: Date) =>
  d.toLocaleDateString(locale, { day: "numeric", month: "long" })

export const presets = [
  { days: 1, label: "Today" },
  { days: 7, label: "Last 7 days" },
  { days: 30, label: "Last 30 days" },
  { days: 90, label: "Last 90 days" },
  { days: 365, label: "Last 12 months" },
]

export type Period = (
  | { kind: "preset"; days: number } // Moves with today.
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

export function readPeriod(q: URLSearchParams, today: string): Period {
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
      year:
        start.getFullYear() === new Date().getFullYear()
          ? undefined
          : "numeric",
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
  const preset = presets.find((p) => String(p.days) === q.get("days"))
  const { days, label } = preset ?? presets[2]
  const from = parseDay(today)
  from.setDate(from.getDate() - days + 1)
  return {
    kind: "preset",
    days,
    label,
    from: ymd(from),
    to: today,
    phrase: days === 1 ? "today" : `in the ${label.toLowerCase()}`,
    before:
      days === 1
        ? "yesterday by this time"
        : days === 365
          ? "the year before"
          : `the ${days} days before`,
  }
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

export class HTTPError extends Error {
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
  e instanceof HTTPError && e.message
    ? e.message
    : "The server did not answer. Check that GoCounter is running."
