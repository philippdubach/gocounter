import { lazy, Suspense, useState, type ReactNode } from "react"
import { Compare } from "@/components/compare"
import { Boundary } from "@/components/failure"
import { Goals } from "@/components/goals"
import { Hours } from "@/components/hours"
import { SearchTerms } from "@/components/search-terms"
import { Speed } from "@/components/speed"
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
  detailOf,
  duration,
  fieldsOf,
  filterLabel,
  isField,
  nameOf,
  percent,
  share,
  type Dimension,
  type Field,
  type Row,
  type Stats,
} from "@/lib/stats"
import type { View } from "@/lib/view"

const WorldMap = lazy(() => import("@/components/world-map"))

const head = "h-8 px-2 text-right font-normal text-muted-foreground"
const cell = "w-px px-2 py-0.5 text-right tabular-nums"

const withReading: (Dimension | Field)[] = [
  "page",
  "channel",
  "source",
  "campaign",
]

// One list of values. Pages and sources also show how well they were read, and
// with a goal, every list shows how many of its visitors reached it.
function Breakdown({
  dim,
  stats,
  view,
  initial,
}: {
  dim: Dimension | Field
  stats: Stats
  view: View
  initial: number
}) {
  const rows: Row[] = stats.breakdowns[dim] ?? []
  const goal = stats.goals.find((g) => g.id === stats.goal)
  const [all, setAll] = useState(false)
  // On a phone there is room for one column besides visitors: the goal, if any.
  const reading =
    (isField(dim) || withReading.includes(dim)) && stats.totals.seconds !== null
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
              <span className="sr-only">{filterLabel(dim)}</span>
            </TableHead>
            <TableHead className={head}>Visitors</TableHead>
            <TableHead className={head + " max-sm:hidden"}>Change</TableHead>
            {dim === "page" && (
              <TableHead className={head + " max-sm:hidden"}>Views</TableHead>
            )}
            {reading && (
              <>
                <TableHead className={head + " max-sm:hidden"}>
                  Reading time
                </TableHead>
                <TableHead className={head + (goal ? " max-sm:hidden" : "")}>
                  Finished
                </TableHead>
              </>
            )}
            {goal && (
              <TableHead
                className={head + " max-w-28 truncate"}
                title={`Share of visitors who reached “${goal.name}” that day`}
              >
                {goal.name}
              </TableHead>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((r) => {
            const name = nameOf(dim, r.value, view.filters, rows)
            const title = dim === "page" ? r.title : undefined
            return (
              <TableRow
                key={r.value}
                className="group border-0 hover:bg-transparent"
              >
                <TableCell className="max-w-0 py-0.5 pl-0">
                  <button
                    type="button"
                    title={`Filter by ${title ? title + " " : ""}${name}`}
                    onClick={() => view.setFilter(dim, r.value)}
                    className="relative flex h-8 w-full cursor-pointer items-center gap-2 overflow-hidden rounded-md px-2 text-left outline-none group-hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                  >
                    <span
                      aria-hidden
                      className="absolute inset-y-0 left-0 rounded-md bg-chart-1/10 dark:bg-chart-1/20"
                      style={{ width: `${(r.visitors / max) * 100}%` }}
                    />
                    <span className="relative truncate">{title || name}</span>
                    {title && (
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
                {dim === "page" && (
                  <TableCell className={cell + " max-sm:hidden"}>
                    {count(r.views)}
                  </TableCell>
                )}
                {reading && (
                  <>
                    <TableCell className={cell + " max-sm:hidden"}>
                      {r.seconds === undefined ? "–" : duration(r.seconds)}
                    </TableCell>
                    <TableCell
                      className={cell + (goal ? " max-sm:hidden" : "")}
                    >
                      {r.finished === undefined ? "–" : percent(r.finished)}
                    </TableCell>
                  </>
                )}
                {goal && (
                  <TableCell
                    className={cell}
                    title={`${count(r.converted ?? 0)} of ${count(r.visitors)}`}
                  >
                    {share(r.converted ?? 0, r.visitors)}
                  </TableCell>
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

// Within one country, its regions say more than the country again.
function openDetail(dim: Dimension, stats: Stats, view: View): Dimension {
  const detail = detailOf(dim)
  return detail &&
    view.filters.some(([key]) => key === dim) &&
    stats.breakdowns[detail]?.some((r) => r.value)
    ? detail
    : dim
}

type Panel = { label: string; content: ReactNode }

// Tabs that look like headings. One tab is just a heading.
function Tabbed({ label, panels }: { label: string; panels: Panel[] }) {
  return (
    <Tabs
      defaultValue={panels[0].label}
      className="min-w-0 gap-1"
      render={<section aria-label={label} />}
    >
      <TabsList
        variant="line"
        aria-label={label}
        className="-ml-2.5 max-w-[calc(100%+--spacing(2.5))] [scrollbar-width:none] justify-start gap-2 overflow-x-auto"
      >
        {panels.map((p) => (
          <TabsTrigger
            key={p.label}
            value={p.label}
            className="flex-none text-base font-semibold text-muted-foreground group-data-horizontal/tabs:after:hidden"
          >
            {p.label}
          </TabsTrigger>
        ))}
      </TabsList>
      {panels.map((p) => (
        <TabsContent key={p.label} value={p.label}>
          {p.content}
        </TabsContent>
      ))}
    </Tabs>
  )
}

type Props = {
  stats: Stats
  view: View
  owner: boolean
  reload: () => void
}

export function Pages({ stats, view }: Props) {
  return (
    <Tabbed
      label="Pages"
      panels={[
        {
          label: "Pages",
          content: (
            <Breakdown dim="page" stats={stats} view={view} initial={10} />
          ),
        },
        {
          label: "First days",
          content: <Compare key={view.site} stats={stats} view={view} />,
        },
      ]}
    />
  )
}

// What the site says about its pages, if it says anything.
export function Fields({ stats, view }: Props) {
  const fields = fieldsOf(stats)
  if (!fields.length) return null
  return (
    <Tabbed
      label="Fields"
      panels={fields.map((field) => ({
        label: filterLabel(field),
        content: (
          <Breakdown dim={field} stats={stats} view={view} initial={7} />
        ),
      }))}
    />
  )
}

export function Panels({ stats, view, owner, reload }: Props) {
  const list = (first: Dimension): Panel => {
    const dim = openDetail(first, stats, view)
    return {
      label: plurals[dim],
      content: <Breakdown dim={dim} stats={stats} view={view} initial={7} />,
    }
  }
  return (
    <>
      <Tabbed
        label="Where visitors came from"
        panels={[
          list("source"),
          list("channel"),
          list("ref"),
          list("campaign"),
        ]}
      />
      <div className="grid gap-x-14 gap-y-12 md:grid-cols-2">
        <Tabbed
          label="What visitors did"
          panels={[
            {
              label: "Goals",
              content: (
                <Goals
                  key={view.site}
                  stats={stats}
                  view={view}
                  owner={owner}
                  reload={reload}
                />
              ),
            },
            list("event"),
            list("entry"),
          ]}
        />
        <Tabbed
          label="What visitors use"
          panels={[list("device"), list("browser"), list("os")]}
        />
        <Tabbed
          label="Where visitors are"
          panels={[
            {
              label: "Map",
              content: (
                <Boundary what="The map">
                  <Suspense fallback={<div className="aspect-[2/1]" />}>
                    <WorldMap rows={stats.breakdowns.country} view={view} />
                  </Suspense>
                </Boundary>
              ),
            },
            list("country"),
            list("lang"),
          ]}
        />
        <Tabbed
          label="When visitors read"
          panels={[
            { label: "Busiest times", content: <Hours hours={stats.hours} /> },
          ]}
        />
        {owner && (
          <Tabbed
            label="What visitors searched for"
            panels={[
              { label: "Search terms", content: <SearchTerms view={view} /> },
            ]}
          />
        )}
        <Tabbed
          label="How fast pages are"
          panels={[
            {
              label: "Page speed",
              content: <Speed stats={stats} view={view} />,
            },
          ]}
        />
      </div>
    </>
  )
}

const plurals: Record<Dimension, string> = {
  page: "Pages",
  channel: "Channels",
  source: "Sources",
  ref: "Referring pages",
  campaign: "Campaigns",
  entry: "Entry pages",
  event: "Events",
  detail: "Details",
  country: "Countries",
  region: "Regions",
  lang: "Languages",
  device: "Devices",
  browser: "Browsers",
  browserVersion: "Versions",
  os: "Systems",
  osVersion: "Versions",
}
