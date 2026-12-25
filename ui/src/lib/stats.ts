import { locale as pageLocale, t } from "./i18n.ts"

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
export type Unit = "minute" | "hour" | "day" | "week" | "month" // Minutes only of one hour.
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

// Dates and numbers follow the language of the page.
export const locale = pageLocale()

const whole = new Intl.NumberFormat(locale)
const short = new Intl.NumberFormat(locale, {
  notation: "compact",
  maximumFractionDigits: 1,
})
export const count = (n: number) => whole.format(n)
export const compact = (n: number) => (n < 10_000 ? count(n) : short.format(n))
const wholePercent = new Intl.NumberFormat(locale, {
  style: "percent",
  maximumFractionDigits: 0,
})
const smallPercent = new Intl.NumberFormat(locale, {
  style: "percent",
  maximumFractionDigits: 1,
})
const signedPercent = new Intl.NumberFormat(locale, {
  style: "percent",
  signDisplay: "exceptZero",
  maximumFractionDigits: 0,
})
export const percent = (v: number) => wholePercent.format(v)
// Shares that can be small, such as of visitors who sign up.
export const share = (n: number, of: number) => {
  const p = of ? n / of : 0
  if (p > 0 && p < 0.001)
    return t(
      {
        id: "stats.share.tiny",
        defaultMessage: "<{share}",
        description:
          "A share smaller than 0.1%, such as of visitors who reached a goal. share is “0.1%”.",
      },
      { share: smallPercent.format(0.001) }
    )
  return (p > 0 && p < 0.1 ? smallPercent : wholePercent).format(p)
}
const minutes = new Intl.DurationFormat(locale, { style: "narrow" })
export const duration = (v: number) => {
  const s = Math.round(v)
  return minutes.format(
    s < 60 ? { seconds: s } : { minutes: Math.floor(s / 60), seconds: s % 60 }
  )
}

export function change(now: number, before: number) {
  if (!before)
    return now
      ? t({
          id: "stats.change.new",
          defaultMessage: "new",
          description:
            "In the Change column of a list: the value had no visitors in the period before. Short, lower case if the language allows.",
        })
      : ""
  return signedPercent.format(Math.round(((now - before) / before) * 100) / 100)
}

// The pages in the order the owner chose. The server sends the 100 with the
// most visitors, sorted so, and also the 100 with the most views; these are the
// first 100 by the number chosen. Ties go by address, as on the server.
export function pagesBy(rows: Row[], by: "views" | "visitors"): Row[] {
  const sorted =
    by === "visitors"
      ? rows
      : [...rows].sort(
          (a, b) =>
            b.views - a.views ||
            (a.value < b.value ? -1 : a.value > b.value ? 1 : 0)
        )
  return sorted.slice(0, 100)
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
  page: {
    label: t({
      id: "stats.dimension.page",
      defaultMessage: "Page",
      description:
        "Name of a filter and column: A page of the website, as a filter or list name.",
    }),
  },
  channel: {
    label: t({
      id: "stats.dimension.channel",
      defaultMessage: "Channel",
      description:
        "Name of a filter and column: The kind of source a visit came from, such as search or social media.",
    }),
    empty: t({
      id: "stats.dimension.channel.empty",
      defaultMessage: "Direct or unknown",
      description:
        "A channel that is not known, because the visit came without one. In lists of sources and channels.",
    }),
  },
  source: {
    label: t({
      id: "stats.dimension.source",
      defaultMessage: "Source",
      description:
        "Name of a filter and column: Where a visit came from, such as Google or a newsletter.",
    }),
    empty: t({
      id: "stats.dimension.source.empty",
      defaultMessage: "Direct or unknown",
      description:
        "A source that is not known, because the visit came without one. In lists of sources and channels.",
    }),
  },
  ref: {
    label: t({
      id: "stats.dimension.ref",
      defaultMessage: "Referring page",
      description:
        "Name of a filter and column: The page with the link the visitor followed.",
    }),
  },
  campaign: {
    label: t({
      id: "stats.dimension.campaign",
      defaultMessage: "Campaign",
      description:
        "Name of a filter and column: A marketing campaign, from utm_campaign.",
    }),
  },
  entry: {
    label: t({
      id: "stats.dimension.entry",
      defaultMessage: "Entry page",
      description:
        "Name of a filter and column: The first page a visitor opened.",
    }),
  },
  event: {
    label: t({
      id: "stats.dimension.event",
      defaultMessage: "Event",
      description:
        "Name of a filter and column: Something visitors did, such as clicking a button.",
    }),
  },
  detail: {
    label: t({
      id: "stats.dimension.detail",
      defaultMessage: "Detail",
      description:
        "Name of a filter and column: More about an event, such as which button.",
    }),
  },
  country: {
    label: t({
      id: "stats.dimension.country",
      defaultMessage: "Country",
      description: "Name of a filter and column: The visitor's country.",
    }),
    format: names("region"),
  },
  region: {
    label: t({
      id: "stats.dimension.region",
      defaultMessage: "Region",
      description:
        "Name of a filter and column: A region within a country, such as a state.",
    }),
  },
  lang: {
    label: t({
      id: "stats.dimension.lang",
      defaultMessage: "Language",
      description:
        "Name of a filter and column: The language of the visitor's browser.",
    }),
    format: names("language"),
  },
  device: {
    label: t({
      id: "stats.dimension.device",
      defaultMessage: "Device",
      description: "Name of a filter and column: Phone, tablet or computer.",
    }),
  },
  browser: {
    label: t({
      id: "stats.dimension.browser",
      defaultMessage: "Browser",
      description:
        "Name of a filter and column: The visitor's web browser, such as Firefox.",
    }),
  },
  browserVersion: {
    label: t({
      id: "stats.dimension.browserVersion",
      defaultMessage: "Browser version",
      description:
        "Name of a filter and column: The version of the web browser.",
    }),
  },
  os: {
    label: t({
      id: "stats.dimension.os",
      defaultMessage: "System",
      description:
        "Name of a filter and column: The operating system, such as Android or Windows.",
    }),
  },
  osVersion: {
    label: t({
      id: "stats.dimension.osVersion",
      defaultMessage: "System version",
      description:
        "Name of a filter and column: The version of the operating system.",
    }),
  },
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
  if (key === "search")
    return t({
      id: "stats.filter.search",
      defaultMessage: "Pages containing",
      description:
        "Label of a filter that keeps only pages whose address or title contains a text; the text follows.",
    })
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
  if (value !== "") return d.format?.(value) ?? value
  return (
    d.empty ??
    t({
      id: "stats.unknown",
      defaultMessage: "Unknown",
      description:
        "A value that is missing, such as a country the server could not tell.",
    })
  )
}

export type MetricKey = keyof Totals | "converted"
export type Metric = {
  key: MetricKey
  label: string
  hint: string
  // The name after a value in the chart's tooltip, as in "1,204 visitors".
  after: (value: number) => string
  format: (v: number) => string
}
export const metrics: (Metric & { key: keyof Totals })[] = [
  {
    key: "views",
    label: t({
      id: "stats.metric.views",
      defaultMessage: "Views",
      description:
        "Name of a number above the chart and a column: Number of pages opened.",
    }),
    hint: t({
      id: "stats.metric.views.hint",
      defaultMessage: "Pages opened, including repeat views.",
      description: "Explains the number “Views” in a tooltip.",
    }),
    after: (value) =>
      t(
        {
          id: "stats.metric.views.after",
          defaultMessage: "{value, plural, one {view} other {views}}",
          description:
            "The number “views” named after its value in a chart tooltip, as in “1,204 views”. value is that number; choose the form that follows it. Lower case where the language uses it.",
        },
        { value }
      ),
    format: count,
  },
  {
    key: "visitors",
    label: t({
      id: "stats.metric.visitors",
      defaultMessage: "Visitors",
      description:
        "Name of a number above the chart and a column: Number of distinct people.",
    }),
    hint: t({
      id: "stats.metric.visitors.hint",
      defaultMessage:
        "Distinct people per day. Someone who returns the next day counts again.",
      description: "Explains the number “Visitors” in a tooltip.",
    }),
    after: (value) =>
      t(
        {
          id: "stats.metric.visitors.after",
          defaultMessage: "{value, plural, one {visitor} other {visitors}}",
          description:
            "The number “visitors” named after its value in a chart tooltip, as in “1,204 visitors”. value is that number; choose the form that follows it. Lower case where the language uses it.",
        },
        { value }
      ),
    format: count,
  },
  {
    key: "seconds",
    label: t({
      id: "stats.metric.seconds",
      defaultMessage: "Reading time",
      description:
        "Name of a number above the chart and a column: How long a page was read.",
    }),
    hint: t({
      id: "stats.metric.seconds.hint",
      defaultMessage: "The median time a page was visible, without idle time.",
      description: "Explains the number “Reading time” in a tooltip.",
    }),
    after: () =>
      t({
        id: "stats.metric.seconds.after",
        defaultMessage: "reading time",
        description:
          "The number “seconds” named after its value in a chart tooltip, as in “1m 20s reading time”. Lower case where the language uses it.",
      }),
    format: duration,
  },
  {
    key: "finished",
    label: t({
      id: "stats.metric.finished",
      defaultMessage: "Finished",
      description:
        "Name of a number above the chart and a column: Share of views read to the end.",
    }),
    hint: t({
      id: "stats.metric.finished.hint",
      defaultMessage:
        "Views where 90% of the article was on screen and the reader stayed at least 10 seconds.",
      description: "Explains the number “Finished” in a tooltip.",
    }),
    after: () =>
      t({
        id: "stats.metric.finished.after",
        defaultMessage: "finished",
        description:
          "The number “finished” named after its value in a chart tooltip, as in “42% finished”. Lower case where the language uses it.",
      }),
    format: percent,
  },
  {
    key: "bounce",
    label: t({
      id: "stats.metric.bounce",
      defaultMessage: "One page only",
      description:
        "Name of a number above the chart and a column: Share of visitors who left after one page (bounce rate).",
    }),
    hint: t({
      id: "stats.metric.bounce.hint",
      defaultMessage: "Visitors who opened one page and did nothing else.",
      description: "Explains the number “One page only” in a tooltip.",
    }),
    after: () =>
      t({
        id: "stats.metric.bounce.after",
        defaultMessage: "one page only",
        description:
          "The number “bounce” named after its value in a chart tooltip, as in “61% one page only”. Lower case where the language uses it.",
      }),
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
  {
    key: "1",
    days: 1,
    label: t({
      id: "stats.period.1",
      defaultMessage: "Today",
      description:
        "A period in the period menu, and the title of the dashboard's period.",
    }),
  },
  {
    key: "24h",
    days: 2,
    label: t({
      id: "stats.period.24h",
      defaultMessage: "Last 24 hours",
      description:
        "A period in the period menu, and the title of the dashboard's period.",
    }),
  }, // Touches two days.
  {
    key: "7",
    days: 7,
    label: t({
      id: "stats.period.7",
      defaultMessage: "Last 7 days",
      description:
        "A period in the period menu, and the title of the dashboard's period.",
    }),
  },
  {
    key: "30",
    days: 30,
    label: t({
      id: "stats.period.30",
      defaultMessage: "Last 30 days",
      description:
        "A period in the period menu, and the title of the dashboard's period.",
    }),
  },
  {
    key: "90",
    days: 90,
    label: t({
      id: "stats.period.90",
      defaultMessage: "Last 90 days",
      description:
        "A period in the period menu, and the title of the dashboard's period.",
    }),
  },
  {
    key: "365",
    days: 365,
    label: t({
      id: "stats.period.365",
      defaultMessage: "Last 12 months",
      description:
        "A period in the period menu, and the title of the dashboard's period.",
    }),
  },
] as const
export type PresetKey = (typeof presets)[number]["key"]

export type Period = (
  | { kind: "preset"; key: PresetKey } // Moves with the clock.
  | { kind: "range" } // Fixed days.
  | { kind: "hour"; hour: number } // One hour of the day from, which is also to.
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
  const hour = q.get("hour")
  if (isDay(a) && a === b && hour !== null && /^(1?\d|2[0-3])$/.test(hour))
    return hourPeriod(a, Number(hour))
  if (isDay(a) && isDay(b)) {
    const [from, to] = a <= b ? [a, b] : [b, a]
    const start = parseDay(from)
    const end = parseDay(to)
    const days = daysIn({ from, to })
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
          ? t(
              {
                id: "stats.phrase.day",
                defaultMessage: "on {day}",
                description:
                  "Ends the sentence “4,318 visitors …” above the chart. day is a date such as “3 May”.",
              },
              { day: dayMonth(start) }
            )
          : t(
              {
                id: "stats.phrase.range",
                defaultMessage: "from {from} to {to}",
                description:
                  "Ends the sentence “4,318 visitors …” above the chart. from and to are dates such as “3 May”.",
              },
              { from: dayMonth(start), to: dayMonth(end) }
            ),
      before: t(
        {
          id: "stats.before.days",
          defaultMessage:
            "{days, plural, one {the day before} other {the # days before}}",
          description:
            "Ends the comparison “34% more than …” in the sentence above the chart. The same number of days just before the chosen days.",
        },
        { days }
      ),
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
    phrase: presetPhrase(key),
    before: beforePreset(key),
  }
}

// The start of an hour of a day, by the browser's clock. Hour 24 is the next
// midnight.
const hourAt = (day: string, hour: number) => {
  const d = parseDay(day)
  d.setHours(hour)
  return d
}

// For the axis, where the times line up.
const clock = (d: Date) =>
  d.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" })

// For a sentence.
const time = (d: Date) =>
  d.toLocaleTimeString(locale, { hour: "numeric", minute: "2-digit" })

// One hour of a day, compared with the hour before.
function hourPeriod(day: string, hour: number): Period {
  const start = hourAt(day, hour)
  const end = hourAt(day, hour + 1)
  return {
    kind: "hour",
    hour,
    from: day,
    to: day,
    label: new Intl.DateTimeFormat(locale, {
      day: "numeric",
      month: "short",
      year: yearIfOther(start),
      hour: "2-digit",
      minute: "2-digit",
    }).formatRange(start, end),
    phrase: t(
      {
        id: "stats.phrase.hour",
        defaultMessage: "on {day} from {start} to {end}",
        description:
          "Ends the sentence “4,318 visitors …” above the chart when it shows one hour. day is a date such as “3 May”; start and end are times such as 14:00 and 15:00.",
      },
      { day: dayMonth(start), start: time(start), end: time(end) }
    ),
    before: t({
      id: "stats.before.hour",
      defaultMessage: "the hour before",
      description:
        "Ends the comparison “34% more than …” in the sentence above the chart when it shows one hour.",
    }),
  }
}

// How many days a period touches.
export const daysIn = (period: { from: string; to: string }) =>
  Math.round(
    (parseDay(period.to).getTime() - parseDay(period.from).getTime()) /
      86_400_000
  ) + 1

export type Step =
  | { kind: "preset"; key: PresetKey }
  | { kind: "range"; from: string; to: string }
  | { kind: "hour"; day: string; hour: number }

// The period of the same length just before or after this one. None follows
// a period that ends today, and the last 24 hours have none, because they are
// counted by the hour. A step never goes past today, and one that ends today
// is the preset of its length, so that today is again compared with yesterday
// up to the same hour. An hour steps to the next one that has begun; where the
// clock changes, a step skips the hour that is missing or comes twice.
export function stepPeriod(
  period: Period,
  today: string,
  way: "back" | "next",
  now = new Date()
): Step | null {
  if (period.kind === "hour") {
    let at = hourAt(period.from, period.hour)
    do {
      at = new Date(at.getTime() + (way === "back" ? -1 : 1) * 3_600_000)
    } while (ymd(at) === period.from && at.getHours() === period.hour)
    return at > now ? null : { kind: "hour", day: ymd(at), hour: at.getHours() }
  }
  if (period.kind === "preset" && period.key === "24h") return null
  if (way === "next" && period.to >= today) return null
  const days = daysIn(period)
  const day = parseDay(period.to)
  day.setDate(day.getDate() + (way === "back" ? -days : days))
  const to = ymd(day) > today ? today : ymd(day)
  const from = parseDay(to)
  from.setDate(from.getDate() - days + 1)
  const preset = presets.find((p) => p.key !== "24h" && p.days === days)
  if (to === today && preset) return { kind: "preset", key: preset.key }
  return { kind: "range", from: ymd(from), to }
}

function presetPhrase(key: PresetKey) {
  switch (key) {
    case "1":
      return t({
        id: "stats.phrase.today",
        defaultMessage: "today",
        description: "Ends the sentence “4,318 visitors …” above the chart.",
      })
    case "24h":
      return t({
        id: "stats.phrase.24h",
        defaultMessage: "in the last 24 hours",
        description: "Ends the sentence “4,318 visitors …” above the chart.",
      })
    case "365":
      return t({
        id: "stats.phrase.365",
        defaultMessage: "in the last 12 months",
        description: "Ends the sentence “4,318 visitors …” above the chart.",
      })
    case "7":
    case "30":
    case "90":
      return t(
        {
          id: "stats.phrase.days",
          defaultMessage: "in the last {days} days",
          description:
            "Ends the sentence “4,318 visitors …” above the chart. days is 7, 30 or 90.",
        },
        { days: Number(key) }
      )
  }
}

function beforePreset(key: PresetKey) {
  switch (key) {
    case "1":
      return t({
        id: "stats.before.today",
        defaultMessage: "by this time yesterday",
        description:
          "Ends the comparison “34% more than …” in the sentence above the chart. Compares today so far with yesterday up to the same hour.",
      })
    case "24h":
      return t({
        id: "stats.before.24h",
        defaultMessage: "the 24 hours before",
        description:
          "Ends the comparison “34% more than …” in the sentence above the chart.",
      })
    case "365":
      return t({
        id: "stats.before.365",
        defaultMessage: "the year before",
        description:
          "Ends the comparison “34% more than …” in the sentence above the chart.",
      })
    case "7":
    case "30":
    case "90":
      return t(
        {
          id: "stats.before.days",
          defaultMessage:
            "{days, plural, one {the day before} other {the # days before}}",
          description:
            "Ends the comparison “34% more than …” in the sentence above the chart. The same number of days just before the chosen days.",
        },
        { days: Number(key) }
      )
  }
}

// The line under the hint of a number above the chart: the value that its
// change, or its "was", compares with, and when that was.
export function comparedWith(period: Period, value: string): string {
  const days = () =>
    t(
      {
        id: "stats.compared.days",
        defaultMessage:
          "{days, plural, one {Compared with {value} on the day before.} other {Compared with {value} in the # days before.}}",
        description:
          "Second line of the tooltip on a number above the chart, such as Visitors. value is that number in the same number of days just before the chosen days: a count such as 57, a share such as 45% or a time such as 1m 20s.",
      },
      { value, days: daysIn(period) }
    )
  if (period.kind === "hour")
    return t(
      {
        id: "stats.compared.hour",
        defaultMessage: "Compared with {value} in the hour before.",
        description:
          "Second line of the tooltip on a number above the chart, such as Visitors, when the chart shows one hour. value is that number in the hour before: a count such as 57, a share such as 45% or a time such as 1m 20s.",
      },
      { value }
    )
  if (period.kind === "range") return days()
  switch (period.key) {
    case "1":
      return t(
        {
          id: "stats.compared.today",
          defaultMessage: "Compared with {value} by this time yesterday.",
          description:
            "Second line of the tooltip on a number above the chart, such as Visitors. value is that number yesterday from midnight up to the same time as now: a count such as 57, a share such as 45% or a time such as 1m 20s.",
        },
        { value }
      )
    case "24h":
      return t(
        {
          id: "stats.compared.24h",
          defaultMessage: "Compared with {value} in the 24 hours before.",
          description:
            "Second line of the tooltip on a number above the chart, such as Visitors. value is that number in the 24 hours before the last 24: a count such as 57, a share such as 45% or a time such as 1m 20s.",
        },
        { value }
      )
    case "365":
      return t(
        {
          id: "stats.compared.365",
          defaultMessage: "Compared with {value} in the year before.",
          description:
            "Second line of the tooltip on a number above the chart, such as Visitors. value is that number in the 12 months before the last 12: a count such as 57, a share such as 45% or a time such as 1m 20s.",
        },
        { value }
      )
    case "7":
    case "30":
    case "90":
      return days()
  }
}

const daysPer: Record<Unit, number> = {
  minute: 1 / 1440,
  hour: 1 / 24,
  day: 1,
  week: 7,
  month: 30,
}
const unitKeys = Object.keys(daysPer) as Unit[]

// The points of a chart. Hours and days that have not happened yet are gaps,
// not zeros.
export function pointsOf(stats: Stats, key: MetricKey) {
  const now = new Date()
  return stats.series.map((p) => ({
    start: p.start,
    value: new Date(p.start) > now ? null : p[key],
  }))
}

// The units that give a chart between two and 800 points, the server's limit.
export function unitsFor(
  period: Pick<Period, "from" | "to"> & {
    kind?: Period["kind"]
    key?: PresetKey
  }
): Unit[] {
  if (period.kind === "hour") return ["minute"]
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
    case "minute":
      return clock(d)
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
      return long
        ? t(
            {
              id: "stats.week",
              defaultMessage: "Week of {day}",
              description:
                "Tooltip of a point in a chart by weeks. day is the first day of the week, such as “3 May”.",
            },
            { day: s }
          )
        : s
    }
    case "month":
      return d.toLocaleDateString(locale, {
        month,
        year: long ? "numeric" : "2-digit",
      })
  }
}

// The period that a click on a point of the chart opens: its hour or day, or
// its week or month cut to the period shown. A minute opens nothing, and
// neither does a point that has not begun.
export function pointPeriod(
  start: string,
  unit: Unit,
  period: Pick<Period, "from" | "to">,
  now = new Date()
): Step | null {
  if (new Date(start) > now) return null
  const day = start.slice(0, 10)
  switch (unit) {
    case "minute":
      return null
    case "hour":
      return { kind: "hour", day, hour: Number(start.slice(11, 13)) }
    case "day":
      return { kind: "range", from: day, to: day }
    case "week":
    case "month": {
      const end = parseDay(day)
      if (unit === "week") end.setDate(end.getDate() + 6)
      else end.setMonth(end.getMonth() + 1, 0)
      return {
        kind: "range",
        from: day > period.from ? day : period.from,
        to: ymd(end) < period.to ? ymd(end) : period.to,
      }
    }
  }
}

// How the address holds the part of the period that a point of the chart
// stands for, in `at`: a day, two days joined by "..", or a day and an hour
// such as 2026-05-03T14.
export function stepKey(step: Step) {
  switch (step.kind) {
    case "preset":
      return step.key
    case "range":
      return step.from === step.to ? step.from : `${step.from}..${step.to}`
    case "hour":
      return `${step.day}T${String(step.hour).padStart(2, "0")}`
  }
}

export const periodKey = (p: Period) =>
  p.kind === "hour"
    ? stepKey({ kind: "hour", day: p.from, hour: p.hour })
    : stepKey({ kind: "range", from: p.from, to: p.to })

// The period that `at` names, if it lies inside the period shown.
export function readFocus(
  at: string | null,
  period: Period,
  today: string,
  usual: PresetKey
): Period | null {
  const hour = /^(\d{4}-\d{2}-\d{2})T(\d{2})$/.exec(at ?? "")
  const days = /^(\d{4}-\d{2}-\d{2})(?:\.\.(\d{4}-\d{2}-\d{2}))?$/.exec(
    at ?? ""
  )
  let from, to, hh
  if (hour && Number(hour[2]) < 24) [from, to, hh] = [hour[1], hour[1], hour[2]]
  else if (days) [from, to] = [days[1], days[2] ?? days[1]]
  else return null
  const q = new URLSearchParams({ from, to })
  if (hh) q.set("hour", String(Number(hh)))
  const focus = readPeriod(q, today, usual)
  return focus.kind !== "preset" &&
    focus.from >= period.from &&
    focus.to <= period.to
    ? focus
    : null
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
  if (r.status === 401) forget()
  // Only a request with a tag is told that nothing changed.
  if (!r.ok && r.status !== 304)
    throw new HTTPError(r.status, (await r.text()).trim())
  return r
}

export async function get<T>(url: string, signal?: AbortSignal): Promise<T> {
  return (await request(url, { signal })).json()
}

// The last answer of getKept and its tag. It is only in the memory of this page:
// the browser itself may not keep it, or it would outlive signing out.
type Kept = { url?: string; tag?: string; data?: unknown }
let kept: Kept = {}

// For signing out. A request still on its way keeps its answer in the old object.
export function forget() {
  kept = {}
}

// Like get, for what is asked again and again: with the tag of the last answer, the
// server says so if it still holds, instead of sending it once more.
export async function getKept<T>(
  url: string,
  signal?: AbortSignal
): Promise<T> {
  const mine = kept
  const { tag, data } = mine.url === url ? mine : {}
  const headers = tag ? { "If-None-Match": tag } : undefined
  const r = await request(url, { signal, headers, cache: "no-store" })
  if (r.status === 304) return data as T
  const fresh: T = await r.json()
  mine.url = url
  mine.tag = r.headers.get("ETag") ?? undefined
  mine.data = fresh
  return fresh
}

export const post = (url: string, body?: string) =>
  request(url, { method: "POST", body })

// Why a request failed, as a sentence.
export const reason = (e: unknown) =>
  e instanceof Told && e.message
    ? e.message
    : t({
        id: "stats.noAnswer",
        defaultMessage:
          "The server did not answer. Check that GoCounter is running.",
        description:
          "Shown when a request to the server failed without a message.",
      })
