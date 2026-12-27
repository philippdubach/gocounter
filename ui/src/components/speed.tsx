import {
  CircleAlertIcon,
  CircleCheckIcon,
  CircleXIcon,
  type LucideIcon,
} from "lucide-react"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { t } from "@/lib/i18n"
import { goodLCP, slowestPages } from "@/lib/slowest"
import { locale, type Pace, type Stats } from "@/lib/stats"
import type { View } from "@/lib/view"

const milliseconds = new Intl.NumberFormat(locale, {
  style: "unit",
  unit: "millisecond",
  maximumFractionDigits: 0,
})
const seconds = new Intl.NumberFormat(locale, {
  style: "unit",
  unit: "second",
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
})
const shift = new Intl.NumberFormat(locale, {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})
const time = (ms: number) =>
  ms < 1000 ? milliseconds.format(ms) : seconds.format(ms / 1000)

// The limits are those of web.dev/articles/vitals.
const measures: {
  key: Exclude<keyof Pace, "views">
  label: string
  hint: string
  good?: number // Google has no limits for all of them.
  poor?: number
  format: (v: number) => string
}[] = [
  {
    key: "lcp",
    label: t({
      id: "speed.lcp",
      defaultMessage: "Main content appears",
      description:
        "Row in the table of page speed: the time until the main content of a page appears.",
    }),
    hint: t({
      id: "speed.lcp.hint",
      defaultMessage: "Largest Contentful Paint (LCP)",
      description:
        "Tooltip of the row “Main content appears”: the name of the measure from Google. Keep the English name if your language has none.",
    }),
    good: goodLCP,
    poor: 4000,
    format: time,
  },
  {
    key: "load",
    label: t({
      id: "speed.load",
      defaultMessage: "Everything has loaded",
      description:
        "Row in the table of page speed: the time until a page has loaded completely.",
    }),
    hint: t({
      id: "speed.load.hint",
      defaultMessage:
        "The load event, after all pictures and scripts of the page",
      description:
        "Tooltip of the row “Everything has loaded”. “load” is the name of a browser event.",
    }),
    format: time,
  },
  {
    key: "inp",
    label: t({
      id: "speed.inp",
      defaultMessage: "Reacts to a click or key",
      description:
        "Row in the table of page speed: how long a page takes to react to a click or key press.",
    }),
    hint: t({
      id: "speed.inp.hint",
      defaultMessage: "Interaction to Next Paint (INP)",
      description:
        "Tooltip of the row “Reacts to a click or key”: the name of the measure from Google. Keep the English name if your language has none.",
    }),
    good: 200,
    poor: 500,
    format: time,
  },
  {
    key: "cls",
    label: t({
      id: "speed.cls",
      defaultMessage: "Content jumps about",
      description:
        "Row in the table of page speed: how much the content of a page moves while it loads.",
    }),
    hint: t({
      id: "speed.cls.hint",
      defaultMessage: "Cumulative Layout Shift (CLS)",
      description:
        "Tooltip of the row “Content jumps about”: the name of the measure from Google. Keep the English name if your language has none.",
    }),
    good: 0.1,
    poor: 0.25,
    format: (v) => shift.format(v),
  },
  {
    key: "ttfb",
    label: t({
      id: "speed.ttfb",
      defaultMessage: "Server answers",
      description:
        "Row in the table of page speed: the time until the server sends the first byte.",
    }),
    hint: t({
      id: "speed.ttfb.hint",
      defaultMessage: "Time to First Byte (TTFB)",
      description:
        "Tooltip of the row “Server answers”: the name of the measure from Google. Keep the English name if your language has none.",
    }),
    good: 800,
    poor: 1800,
    format: time,
  },
]

const ratings = {
  good: {
    label: t({
      id: "speed.good",
      defaultMessage: "Good",
      description:
        "Rating of a page speed measure, read by screen readers next to a green icon.",
    }),
    icon: CircleCheckIcon,
    color: "text-good",
  },
  fair: {
    label: t({
      id: "speed.fair",
      defaultMessage: "Fair",
      description:
        "Rating of a page speed measure, read by screen readers next to a yellow icon.",
    }),
    icon: CircleAlertIcon,
    color: "text-fair",
  },
  poor: {
    label: t({
      id: "speed.poor",
      defaultMessage: "Poor",
      description:
        "Rating of a page speed measure, read by screen readers next to a red icon.",
    }),
    icon: CircleXIcon,
    color: "text-destructive",
  },
} satisfies Record<string, { label: string; icon: LucideIcon; color: string }>

const rate = (v: number, good: number, poor: number) =>
  ratings[v <= good ? "good" : v <= poor ? "fair" : "poor"]

function Rated({ v, m }: { v: number; m: (typeof measures)[number] }) {
  if (m.good === undefined || m.poor === undefined) return m.format(v)
  const { label, icon: Icon, color } = rate(v, m.good, m.poor)
  return (
    <span className="inline-flex items-center gap-1.5">
      <Icon aria-label={label} className={`size-4 ${color}`} />
      {m.format(v)}
    </span>
  )
}

const head = "h-8 px-2 text-end font-normal text-muted-foreground"
const cell = "w-px px-2 py-1.5 text-end tabular-nums"

export function Speed({ stats, view }: { stats: Stats; view: View }) {
  const { pace, prevPace, breakdowns } = stats
  if (!pace.views) {
    return (
      <p className="py-6 text-sm text-pretty text-muted-foreground">
        {t({
          id: "speed.nothing",
          defaultMessage:
            "Nothing measured in this period. The tracking script measures speed by itself; imported visits have none.",
          description:
            "Shown instead of the table of page speed when no view in the period has measurements.",
        })}
      </p>
    )
  }
  const slow = slowestPages(breakdowns.page)
  return (
    <>
      <Table>
        <TableHeader className="[&_tr]:border-0">
          <TableRow className="hover:bg-transparent">
            <TableHead className={head + " ps-2 text-start"}>
              {t({
                id: "speed.quartile",
                defaultMessage: "For 3 of 4 views",
                description:
                  "First column head of the table of page speed: the times shown hold for three of four page views, or better.",
              })}
            </TableHead>
            <TableHead className={head}>
              {t({
                id: "speed.now",
                defaultMessage: "This period",
                description:
                  "Column head in the table of page speed: values in the chosen period.",
              })}
            </TableHead>
            <TableHead className={head}>
              {t({
                id: "speed.before",
                defaultMessage: "Period before",
                description:
                  "Column head in the table of page speed: values in the period before the chosen one.",
              })}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {measures.map((m) => {
            const now = pace[m.key]
            const before = prevPace[m.key]
            return (
              <TableRow key={m.key} className="border-0 hover:bg-transparent">
                <TableCell className="py-1.5" title={m.hint}>
                  {m.label}
                </TableCell>
                <TableCell className={cell}>
                  {now === null ? "–" : <Rated v={now} m={m} />}
                </TableCell>
                <TableCell className={cell + " text-muted-foreground"}>
                  {before === null ? "–" : m.format(before)}
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      {slow.length > 0 && (
        <>
          <h3 className="mt-4 mb-1 px-2 text-sm text-muted-foreground">
            {t({
              id: "speed.slowest",
              defaultMessage: "Slowest pages",
              description:
                "Heading of a short list of the pages whose main content appears slowest, below the table of page speed.",
            })}
          </h3>
          <ul>
            {slow.map((r) => (
              <li key={r.value}>
                <button
                  type="button"
                  onClick={() => view.setFilter("page", r.value)}
                  className="flex h-8 w-full cursor-pointer items-center gap-4 rounded-md px-2 text-start text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                >
                  <span className="truncate">{r.title || r.value}</span>
                  <span className="ms-auto shrink-0 text-xs text-muted-foreground tabular-nums">
                    {t(
                      {
                        id: "speed.pageViews",
                        defaultMessage:
                          "{views, plural, one {# view} other {# views}}",
                        description:
                          "Next to the time of a page under “Slowest pages”: how many views of the page the time was measured in, such as 1,204. Keep it short.",
                      },
                      { views: r.lcpViews! }
                    )}
                  </span>
                  <span className="shrink-0 tabular-nums">
                    <Rated v={r.lcp!} m={measures[0]} />
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <p className="mt-2 px-2 text-xs text-muted-foreground">
        {t(
          {
            id: "speed.measuredIn",
            defaultMessage:
              "Measured in {views, plural, one {# view} other {# views}}.",
            description:
              "Note below the table of page speed. views is the number of page views with measurements, such as 1,204.",
          },
          { views: pace.views }
        )}
      </p>
    </>
  )
}
