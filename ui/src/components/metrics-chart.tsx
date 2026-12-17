import { useState } from "react"
import {
  ChartColumnIcon,
  ChartSplineIcon,
  ChevronDownIcon,
  TableIcon,
} from "lucide-react"
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  ReferenceLine,
  XAxis,
  YAxis,
} from "recharts"
import { Notes } from "@/components/notes"
import { Button } from "@/components/ui/button"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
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
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import {
  change,
  compact,
  count,
  metrics,
  pointLabel,
  share,
  unitsFor,
  type Metric,
  type MetricKey,
  type Stats,
  type Unit,
} from "@/lib/stats"
import type { View } from "@/lib/view"
import type { Settings } from "@/machines/session"

// The goal that is open joins the numbers every site has.
function metricsOf({ goals, goal }: Stats): Metric[] {
  const open = goals.find((g) => g.id === goal)
  if (!open) return metrics
  const hint =
    "Visitors who reached this goal, and their share of all visitors."
  return [
    ...metrics,
    { key: "converted", label: open.name, hint, format: count },
  ]
}

// Hours and days that have not happened yet are gaps, not zeros.
function pointsOf(stats: Stats, key: MetricKey) {
  const now = new Date()
  return stats.series.map((p) => ({
    start: p.start,
    value: new Date(p.start) > now ? null : p[key],
  }))
}

// The last point that begins on or before a day, as both are text in the same
// form.
const pointOf = (day: string, stats: Stats) =>
  stats.series.findLast((p) => p.start.slice(0, 10) <= day)?.start ??
  stats.series[0].start

export function MetricsChart({
  stats,
  view,
  owner,
  style,
  reload,
}: {
  stats: Stats
  view: View
  owner: boolean
  style: Settings["chart"]
  reload: () => void
}) {
  const [picked, setPicked] = useState<MetricKey>("visitors")
  const [form, setForm] = useState<"chart" | "table">("chart")
  const { totals, previous, unit } = stats
  const all = metricsOf(stats)
  const metric = all.find((m) => m.key === picked) ?? all[0]
  const { key } = metric
  const counts = metric.format === count
  const goal = stats.goals.find((g) => g.id === stats.goal)
  const marks = new Map<string, string[]>()
  for (const n of stats.notes) {
    // Hours of one day: the note is at its first.
    const at =
      unit === "hour"
        ? (stats.series.find((p) => p.start.startsWith(n.day))?.start ?? "")
        : pointOf(n.day, stats)
    marks.set(at, [...(marks.get(at) ?? []), n.text])
  }
  const tick = counts ? compact : metric.format

  const points = pointsOf(stats, key)
  const measured = points.filter((p) => p.value !== null)
  const shown = measured.length === 0 ? "empty" : form
  const other = form === "chart" ? "table" : "chart"
  const bars = style === "bars"
  const Chart = bars ? BarChart : AreaChart
  const ChartIcon = bars ? ChartColumnIcon : ChartSplineIcon

  return (
    <Tabs
      value={key}
      onValueChange={(v) => setPicked(v as MetricKey)}
      className="gap-5"
    >
      <TabsList
        variant="line"
        aria-label="Metric shown in the chart"
        className="-mx-2 grid w-[calc(100%+1rem)] grid-cols-2 gap-1 p-0 group-data-horizontal/tabs:h-auto sm:flex sm:justify-start"
      >
        {all.map((m) => {
          const [now, before] =
            m.key === "converted"
              ? [goal!.visitors, goal!.previous]
              : [totals[m.key], previous[m.key]]
          const note =
            m.key === "converted"
              ? share(now ?? 0, totals.visitors)
              : m.key === "visitors" || m.key === "views"
                ? change(now ?? 0, before ?? 0)
                : before === null
                  ? ""
                  : `was ${m.format(before)}`
          return (
            <Tooltip key={m.key}>
              <TooltipTrigger
                delay={600}
                render={
                  <TabsTrigger
                    value={m.key}
                    className="h-auto flex-col items-start gap-0.5 rounded-lg px-2 py-2 group-data-horizontal/tabs:after:hidden hover:bg-muted sm:flex-none sm:pr-4 group-data-[variant=line]/tabs-list:data-active:bg-muted dark:group-data-[variant=line]/tabs-list:data-active:bg-muted"
                  />
                }
              >
                <span className="max-w-32 truncate text-[0.8125rem] font-normal text-muted-foreground">
                  {m.label}
                </span>
                <span className="flex items-baseline gap-2 text-foreground">
                  <span className="text-xl font-semibold tracking-tight tabular-nums">
                    {now === null ? "–" : m.format(now)}
                  </span>
                  <span className="text-xs font-normal text-muted-foreground tabular-nums">
                    {note}
                  </span>
                </span>
              </TooltipTrigger>
              <TooltipContent side="bottom">{m.hint}</TooltipContent>
            </Tooltip>
          )
        })}
        <div className="ml-auto flex items-center self-end text-muted-foreground max-sm:justify-self-end">
          <UnitPicker unit={unit} view={view} />
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Show as ${other}`}
            title={`Show as ${other}`}
            onClick={() => setForm(other)}
          >
            {other === "chart" ? <ChartIcon /> : <TableIcon />}
          </Button>
        </div>
      </TabsList>

      <TabsContent value={key} data-state={shown}>
        {shown === "empty" ? (
          <p className="grid h-56 place-items-center text-muted-foreground">
            Nothing measured in this period.
          </p>
        ) : shown === "table" ? (
          <div className="max-h-80 overflow-y-auto">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className="h-8 px-0 font-normal text-muted-foreground">
                    {unit[0].toUpperCase() + unit.slice(1)}
                  </TableHead>
                  <TableHead className="h-8 px-0 text-right font-normal text-muted-foreground">
                    {metric.label}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {measured.map((p) => (
                  <TableRow key={p.start}>
                    <TableCell className="px-0 py-1.5">
                      {pointLabel(p.start, unit, true)}
                    </TableCell>
                    <TableCell className="px-0 py-1.5 text-right tabular-nums">
                      {metric.format(p.value!)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        ) : (
          <ChartContainer
            config={{ value: { label: metric.label, color: "var(--chart-1)" } }}
            className="aspect-auto h-56 w-full"
          >
            <Chart
              data={points}
              margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
              title={`${metric.label} per ${unit}`}
            >
              <CartesianGrid vertical={false} />
              <XAxis
                dataKey="start"
                tick={{ fill: "var(--muted-foreground)" }}
                tickLine={false}
                axisLine={false}
                tickMargin={10}
                minTickGap={40}
                interval="equidistantPreserveStart"
                tickFormatter={(s: string) => pointLabel(s, unit, false)}
              />
              <YAxis
                width="auto"
                tick={{ fill: "var(--muted-foreground)" }}
                tickLine={false}
                axisLine={false}
                tickCount={4}
                allowDecimals={!counts && key !== "seconds"}
                tickFormatter={(v: number) => tick(v)}
              />
              {[...marks.keys()].map((start) => (
                <ReferenceLine
                  key={start}
                  x={start}
                  stroke="var(--muted-foreground)"
                  strokeDasharray="3 3"
                />
              ))}
              <ChartTooltip
                cursor={
                  bars
                    ? { fill: "var(--muted)", stroke: "none" }
                    : { stroke: "var(--muted-foreground)", strokeWidth: 1 }
                }
                isAnimationActive={false}
                content={
                  <ChartTooltipContent
                    className="bg-popover"
                    formatter={(v) => (
                      <span className="text-sm font-semibold text-foreground tabular-nums">
                        {metric.format(Number(v))}{" "}
                        <span className="font-normal text-muted-foreground">
                          {metric.label.toLowerCase()}
                        </span>
                      </span>
                    )}
                    labelFormatter={(_, p) => {
                      const { start } = p[0].payload
                      return (
                        <>
                          {pointLabel(start, unit, true)}
                          {marks.get(start)?.map((text, i) => (
                            <p key={i} className="max-w-56 text-pretty">
                              {text}
                            </p>
                          ))}
                        </>
                      )
                    }}
                  />
                }
              />
              {bars ? (
                <Bar
                  dataKey="value"
                  fill="var(--color-value)"
                  radius={[3, 3, 0, 0]}
                  maxBarSize={48}
                  // A single visitor stays visible next to thousands.
                  minPointSize={(v) => (v ? 2 : 0)}
                  isAnimationActive={false}
                />
              ) : (
                <Area
                  dataKey="value"
                  type="linear"
                  stroke="var(--color-value)"
                  strokeWidth={2}
                  strokeLinejoin="round"
                  fill="var(--color-value)"
                  fillOpacity={0.08}
                  isAnimationActive={false}
                  dot={measured.length === 1 ? { r: 4, fillOpacity: 1 } : false}
                  activeDot={{
                    r: 5,
                    strokeWidth: 2,
                    stroke: "var(--background)",
                  }}
                />
              )}
            </Chart>
          </ChartContainer>
        )}
        {owner && (
          <Notes
            key={view.site}
            notes={stats.notes}
            view={view}
            reload={reload}
          />
        )}
      </TabsContent>
    </Tabs>
  )
}

const unitNames: Record<Unit, string> = {
  hour: "Hourly",
  day: "Daily",
  week: "Weekly",
  month: "Monthly",
}

function UnitPicker({ unit, view }: { unit: Unit; view: View }) {
  const units = unitsFor(view.period)
  if (units.length < 2) return null
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size="sm"
            className="font-normal"
            aria-label={`Chart: ${unitNames[unit]}`}
          />
        }
      >
        {unitNames[unit]}
        <ChevronDownIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-32">
        <DropdownMenuRadioGroup
          value={unit}
          onValueChange={(u) => view.setUnit(u as Unit)}
        >
          {units.map((u) => (
            <DropdownMenuRadioItem key={u} value={u}>
              {unitNames[u]}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
