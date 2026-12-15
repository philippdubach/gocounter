import { useState } from "react"
import { Button } from "@/components/ui/button"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import {
  change,
  count,
  dimensions,
  display,
  duration,
  percent,
  type Dimension,
  type Row,
  type Stats,
} from "@/lib/stats"
import type { View } from "@/lib/view"

const head = "h-8 px-2 text-right font-normal text-muted-foreground"
const cell = "w-px px-2 py-0.5 text-right tabular-nums"

// One list of values. Only the page list shows the reading columns.
function Breakdown({
  dim,
  rows,
  view,
  initial,
}: {
  dim: Dimension
  rows: Row[]
  view: View
  initial: number
}) {
  const [all, setAll] = useState(false)
  const reading = dim === "page"
  if (!rows.length) {
    return (
      <p className="py-6 text-sm text-muted-foreground">
        {dim === "event"
          ? "No events yet. Add data-gocounter-event to a button to count clicks."
          : "Nothing in this period."}
      </p>
    )
  }
  const max = Math.max(...rows.map((r) => r.visitors))
  const shown = all ? rows : rows.slice(0, initial)
  return (
    <>
      <Table>
        <TableHeader className="[&_tr]:border-0">
          <TableRow className="hover:bg-transparent">
            <TableHead className={head + " pl-0 text-left"}>
              <span className="sr-only">{dimensions[dim].label}</span>
            </TableHead>
            <TableHead className={head}>Visitors</TableHead>
            <TableHead className={head + " max-sm:hidden"}>Change</TableHead>
            {reading && (
              <>
                <TableHead className={head + " max-sm:hidden"}>Views</TableHead>
                <TableHead className={head + " max-sm:hidden"}>
                  Reading time
                </TableHead>
                <TableHead className={head + " pr-0"}>Finished</TableHead>
              </>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((r) => {
            const name = display(dim, r.value)
            return (
              <TableRow
                key={r.value}
                className="group border-0 hover:bg-transparent"
              >
                <TableCell className="max-w-0 py-0.5 pl-0">
                  <button
                    type="button"
                    title={`Filter by ${r.title ? r.title + " " : ""}${name}`}
                    onClick={() => view.setFilter(dim, r.value)}
                    className="relative flex h-8 w-full cursor-pointer items-center gap-2 overflow-hidden rounded-md px-2 text-left outline-none group-hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                  >
                    <span
                      aria-hidden
                      className="absolute inset-y-0 left-0 rounded-md bg-chart-1/10 dark:bg-chart-1/20"
                      style={{ width: `${(r.visitors / max) * 100}%` }}
                    />
                    <span className="relative truncate">{r.title || name}</span>
                    {r.title && (
                      <span className="relative min-w-0 shrink-[4] truncate text-muted-foreground max-sm:hidden">
                        {r.value}
                      </span>
                    )}
                  </button>
                </TableCell>
                <TableCell className={cell}>{count(r.visitors)}</TableCell>
                <TableCell
                  className={cell + " text-muted-foreground max-sm:hidden"}
                >
                  {change(r.visitors, r.previous)}
                </TableCell>
                {reading && (
                  <>
                    <TableCell className={cell + " max-sm:hidden"}>
                      {count(r.views)}
                    </TableCell>
                    <TableCell className={cell + " max-sm:hidden"}>
                      {r.seconds === undefined ? "–" : duration(r.seconds)}
                    </TableCell>
                    <TableCell className={cell + " pr-0"}>
                      {r.finished === undefined ? "–" : percent(r.finished)}
                    </TableCell>
                  </>
                )}
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
      {rows.length > initial && (
        <Button
          variant="ghost"
          size="sm"
          className="mt-1 -ml-0.5 text-muted-foreground"
          aria-expanded={all}
          onClick={() => setAll(!all)}
        >
          {all ? "Show fewer" : `Show ${rows.length - initial} more`}
        </Button>
      )}
    </>
  )
}

export function Pages({ stats, view }: { stats: Stats; view: View }) {
  return (
    <section aria-labelledby="pages">
      <h2 id="pages" className="mb-1 text-base font-semibold">
        Pages
      </h2>
      <Breakdown
        dim="page"
        rows={stats.breakdowns.page}
        view={view}
        initial={10}
      />
    </section>
  )
}

const panels: { label: string; dims: Dimension[] }[] = [
  { label: "Where visitors came from", dims: ["source", "ref", "campaign"] },
  { label: "What visitors did", dims: ["entry", "event"] },
  { label: "Where visitors are", dims: ["country", "lang"] },
  { label: "What visitors use", dims: ["device", "browser", "os"] },
]

export function Panels({ stats, view }: { stats: Stats; view: View }) {
  return (
    <div className="grid gap-x-14 gap-y-12 md:grid-cols-2">
      {panels.map(({ label, dims }) => (
        <Tabs
          key={label}
          defaultValue={dims[0]}
          className="min-w-0 gap-1"
          render={<section aria-label={label} />}
        >
          <TabsList variant="line" aria-label={label} className="-ml-2.5 gap-2">
            {dims.map((d) => (
              <TabsTrigger
                key={d}
                value={d}
                className="text-base font-semibold text-muted-foreground group-data-horizontal/tabs:after:hidden"
              >
                {dimensions[d].label}
              </TabsTrigger>
            ))}
          </TabsList>
          {dims.map((d) => (
            <TabsContent key={d} value={d}>
              <Breakdown
                dim={d}
                rows={stats.breakdowns[d]}
                view={view}
                initial={7}
              />
            </TabsContent>
          ))}
        </Tabs>
      ))}
    </div>
  )
}
