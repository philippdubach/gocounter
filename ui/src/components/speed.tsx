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
import { count, type Pace, type Stats } from "@/lib/stats"
import type { View } from "@/lib/view"

const time = (ms: number) =>
  ms < 1000 ? `${Math.round(ms)} ms` : `${(ms / 1000).toFixed(1)} s`

const goodLCP = 2500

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
    label: "Main content appears",
    hint: "Largest Contentful Paint (LCP)",
    good: goodLCP,
    poor: 4000,
    format: time,
  },
  {
    key: "load",
    label: "Everything has loaded",
    hint: "The load event, after all pictures and scripts of the page",
    format: time,
  },
  {
    key: "inp",
    label: "Reacts to a click or key",
    hint: "Interaction to Next Paint (INP)",
    good: 200,
    poor: 500,
    format: time,
  },
  {
    key: "cls",
    label: "Content jumps about",
    hint: "Cumulative Layout Shift (CLS)",
    good: 0.1,
    poor: 0.25,
    format: (v) => v.toFixed(2),
  },
  {
    key: "ttfb",
    label: "Server answers",
    hint: "Time to First Byte (TTFB)",
    good: 800,
    poor: 1800,
    format: time,
  },
]

const ratings = {
  good: { label: "Good", icon: CircleCheckIcon, color: "text-good" },
  fair: { label: "Fair", icon: CircleAlertIcon, color: "text-fair" },
  poor: { label: "Poor", icon: CircleXIcon, color: "text-destructive" },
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

const head = "h-8 px-2 text-right font-normal text-muted-foreground"
const cell = "w-px px-2 py-1.5 text-right tabular-nums"

export function Speed({ stats, view }: { stats: Stats; view: View }) {
  const { pace, prevPace, breakdowns } = stats
  if (!pace.views) {
    return (
      <p className="py-6 text-sm text-pretty text-muted-foreground">
        Nothing measured in this period. The tracking script measures speed by
        itself; imported visits have none.
      </p>
    )
  }
  const slow = breakdowns.page
    .filter((r) => r.lcp !== undefined && r.lcp > goodLCP)
    .sort((a, b) => b.lcp! - a.lcp!)
    .slice(0, 4)
  return (
    <>
      <Table>
        <TableHeader className="[&_tr]:border-0">
          <TableRow className="hover:bg-transparent">
            <TableHead className={head + " pl-2 text-left"}>
              For 3 of 4 views or better
            </TableHead>
            <TableHead className={head}>Now</TableHead>
            <TableHead className={head}>Before</TableHead>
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
            Slowest pages
          </h3>
          <ul>
            {slow.map((r) => (
              <li key={r.value}>
                <button
                  type="button"
                  onClick={() => view.setFilter("page", r.value)}
                  className="flex h-8 w-full cursor-pointer items-center gap-4 rounded-md px-2 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                >
                  <span className="truncate">{r.title || r.value}</span>
                  <span className="ml-auto shrink-0 tabular-nums">
                    <Rated v={r.lcp!} m={measures[0]} />
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <p className="mt-2 px-2 text-xs text-muted-foreground">
        Measured in {count(pace.views)} {pace.views === 1 ? "view" : "views"}.
      </p>
    </>
  )
}
