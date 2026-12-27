import { useEffect, useReducer, useRef, useState, type ReactNode } from "react"
import {
  ChartColumnIcon,
  ChartSplineIcon,
  ChevronDownIcon,
  TableIcon,
  XIcon,
} from "lucide-react"
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ReferenceLine,
  usePlotArea,
  useXAxisInverseDataSnapScale,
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
import { t } from "@/lib/i18n"
import {
  change,
  compact,
  comparedWith,
  count,
  metrics,
  pointLabels,
  pointPeriod,
  periodKey,
  pointsOf,
  share,
  stepKey,
  unitsFor,
  type Metric,
  type MetricKey,
  type Period,
  type Stats,
  type Unit,
} from "@/lib/stats"
import type { View } from "@/lib/view"
import { chartOf, focusAfter, nextChart } from "@/machines/chart"
import type { Settings } from "@/machines/session"

// The goal that is open joins the numbers every site has.
function metricsOf({ goals, goal }: Stats): Metric[] {
  const open = goals.find((g) => g.id === goal)
  if (!open) return metrics
  const hint = t({
    id: "metricsChart.goal.hint",
    defaultMessage:
      "Visitors who reached this goal, and their share of all visitors.",
    description:
      "Tooltip of the number above the chart that is named after the goal that is open.",
  })
  return [
    ...metrics,
    {
      key: "converted",
      label: open.name,
      hint,
      after: () => open.name,
      format: count,
    },
  ]
}

// The last point that begins on or before a day, as both are text in the same
// form.
const pointOf = (day: string, stats: Stats) =>
  stats.series.findLast((p) => p.start.slice(0, 10) <= day)?.start ??
  stats.series[0].start

export function MetricsChart({
  stats,
  view,
  focus,
  owner,
  style,
  gaps,
  reload,
}: {
  stats: Stats
  view: View
  focus: Period | null // Of the address now; view is the one stats is for.
  owner: boolean
  style: Settings["chart"]
  gaps: boolean // Between bars, which then have round tops.
  reload: () => void
}) {
  const [picked, setPicked] = useState<MetricKey>("views")
  const { totals, previous, unit } = stats
  const all = metricsOf(stats)
  const metric = all.find((m) => m.key === picked) ?? all[0]
  const { key } = metric
  const counts = metric.format === count
  const goal = stats.goals.find((g) => g.id === stats.goal)
  const marks = new Map<string, string[]>()
  for (const n of stats.notes) {
    // Hours or minutes of one day: the note is at its first.
    const at =
      unit === "hour" || unit === "minute"
        ? (stats.series.find((p) => p.start.startsWith(n.day))?.start ?? "")
        : pointOf(n.day, stats)
    marks.set(at, [...(marks.get(at) ?? []), n.text])
  }
  const tick = counts ? compact : metric.format

  const shortLabel = pointLabels(unit, false)
  const longLabel = pointLabels(unit, true)
  const points = pointsOf(stats, key)
  const measured = points.filter((p) => p.value !== null)
  const hasMeasured = measured.length > 0
  const [chart, dispatchChart] = useReducer(nextChart, chartOf(hasMeasured))
  const current = nextChart(chart, { type: "measured", measured: hasMeasured })
  if (current !== chart)
    dispatchChart({ type: "measured", measured: hasMeasured })
  const shown = current.state
  const form = current.state === "empty" ? current.form : current.state
  const other = form === "chart" ? "table" : "chart"
  const bars = style === "bars"
  const Chart = bars ? BarChart : AreaChart
  const ChartIcon = bars ? ChartColumnIcon : ChartSplineIcon

  // A point limits the rest of the dashboard to its part of the period.
  const pointAt = useRef<PointAt>(undefined)
  const touch = () => matchMedia("(hover: none)").matches
  const periodOf = (start: string) => pointPeriod(start, unit, view.period)
  const keyOf = (start: string) => {
    const step = periodOf(start)
    return step && stepKey(step)
  }
  const focusKey = focus && periodKey(focus)
  const focused = focusKey
    ? points.find((p) => keyOf(p.start) === focusKey)?.start
    : undefined
  function choose(start: string) {
    const step = periodOf(start)
    if (!step) return
    view.setFocus(focusAfter(focusKey, stepKey(step)) === null ? null : step)
  }

  return (
    <Tabs
      value={key}
      onValueChange={(v) => setPicked(v as MetricKey)}
      className="gap-3 sm:gap-5"
    >
      <TabsList
        variant="line"
        aria-label={t({
          id: "metricsChart.metrics",
          defaultMessage: "Metric shown in the chart",
          description:
            "Name of the row of numbers above the main chart, such as Visitors and Views; choosing one shows it in the chart. Read by screen readers.",
        })}
        className="-mx-2 grid w-[calc(100%+1rem)] grid-cols-3 gap-1 p-0 group-data-horizontal/tabs:h-auto sm:flex sm:justify-start"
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
                  : t(
                      {
                        id: "metricsChart.was",
                        defaultMessage: "was {value}",
                        description:
                          "Small grey text next to a number above the chart: its value in the period before, such as “was 1m 20s” or “was 45%”. Lower case if the language allows.",
                      },
                      { value: m.format(before) }
                    )
          const against =
            m.key === "converted" || before === null
              ? ""
              : comparedWith(view.period, m.format(before))
          return (
            <Tooltip key={m.key}>
              <TooltipTrigger
                delay={600}
                render={
                  <TabsTrigger
                    value={m.key}
                    className="h-auto flex-col items-start gap-0.5 rounded-lg px-2 py-1.5 group-data-horizontal/tabs:after:hidden hover:bg-muted sm:flex-none sm:pe-4 group-data-[variant=line]/tabs-list:data-active:bg-muted dark:group-data-[variant=line]/tabs-list:data-active:bg-muted"
                  />
                }
              >
                <span className="max-w-full truncate text-xs font-normal text-muted-foreground sm:max-w-32 sm:text-[0.8125rem]">
                  {m.label}
                </span>
                <span className="flex flex-col items-start text-foreground sm:flex-row sm:items-baseline sm:gap-2">
                  <span className="text-xl font-semibold tracking-tight tabular-nums">
                    {now === null ? "–" : m.format(now)}
                  </span>
                  <span className="text-xs font-normal text-muted-foreground tabular-nums">
                    {note}
                  </span>
                </span>
              </TooltipTrigger>
              <TooltipContent
                side="bottom"
                className="flex-col items-start gap-1"
              >
                <span>{m.hint}</span>
                {against && <span>{against}</span>}
              </TooltipContent>
            </Tooltip>
          )
        })}
        <div className="ms-auto flex items-center self-end text-muted-foreground max-sm:justify-self-end">
          <UnitPicker unit={unit} view={view} />
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={showAs(other)}
            title={showAs(other)}
            onClick={() => dispatchChart({ type: "toggle" })}
          >
            {other === "chart" ? <ChartIcon /> : <TableIcon />}
          </Button>
        </div>
      </TabsList>

      <TabsContent value={key} data-state={shown}>
        {shown === "empty" ? (
          <p className="grid h-40 place-items-center text-muted-foreground sm:h-56">
            {t({
              id: "metricsChart.nothing",
              defaultMessage: "Nothing measured in this period.",
              description:
                "Shown instead of the main chart when the chosen number has no values in the period.",
            })}
          </p>
        ) : shown === "table" ? (
          <div className="max-h-80 overflow-y-auto">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className="h-8 px-0 font-normal text-muted-foreground">
                    {t(
                      {
                        id: "metricsChart.table.unit",
                        defaultMessage:
                          "{unit, select, minute {Minute} hour {Hour} day {Day} week {Week} other {Month}}",
                        description:
                          "First column head of the table shown instead of the main chart. unit is minute, hour, day, week or month: one row per minute, hour, day, week or month.",
                      },
                      { unit }
                    )}
                  </TableHead>
                  <TableHead className="h-8 px-0 text-end font-normal text-muted-foreground">
                    {metric.label}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {measured.map((p) => (
                  <TableRow key={p.start}>
                    <TableCell className="px-0 py-1.5">
                      {periodOf(p.start) ? (
                        <button
                          type="button"
                          title={
                            p.start === focused ? showAll() : showOnly(unit)
                          }
                          aria-pressed={p.start === focused}
                          className="rounded-sm underline-offset-4 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50 aria-pressed:font-semibold"
                          onClick={() => choose(p.start)}
                        >
                          {longLabel(p.start)}
                        </button>
                      ) : (
                        longLabel(p.start)
                      )}
                    </TableCell>
                    <TableCell className="px-0 py-1.5 text-end tabular-nums">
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
            className="aspect-auto h-40 w-full sm:h-56"
          >
            <Chart
              // Recharts keeps the point picked last, even when the chart shows
              // another period, and would show its tooltip with the numbers of
              // the point now in that place until the pointer moves.
              key={`${unit} ${points[0]?.start}`}
              barCategoryGap={gaps ? "10%" : 0}
              data={points}
              margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
              title={t(
                {
                  id: "metricsChart.title",
                  defaultMessage:
                    "{metric} per {unit, select, minute {minute} hour {hour} day {day} week {week} other {month}}",
                  description:
                    "Title of the main chart, for screen readers. metric is a name such as “Visitors” or “Reading time”; unit is minute, hour, day, week or month.",
                },
                { metric: metric.label, unit }
              )}
              style={unit === "minute" ? undefined : { cursor: "pointer" }}
              onClick={(_, e) => {
                // A double click chooses the point once; a second time would
                // bring back the whole period.
                if (e.detail > 1 && !touch()) return
                const box = e.currentTarget.getBoundingClientRect()
                const start = pointAt.current?.(
                  e.clientX - box.left,
                  e.clientY - box.top
                )
                if (start) choose(start)
              }}
            >
              <FindPoint
                found={(at) => {
                  pointAt.current = at
                }}
              />
              <CartesianGrid vertical={false} />
              <XAxis
                dataKey="start"
                tick={{ fill: "var(--muted-foreground)" }}
                tickLine={false}
                axisLine={false}
                tickMargin={10}
                minTickGap={40}
                interval="equidistantPreserveStart"
                tickFormatter={shortLabel}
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
              {/* Many bars are too thin to tell the chosen one by its colour. */}
              {focused && (!bars || points.length > 60) && (
                <ReferenceLine
                  x={focused}
                  stroke="var(--foreground)"
                  strokeWidth={2}
                />
              )}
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
                        {t(
                          {
                            id: "metricsChart.point",
                            defaultMessage: "{value} <muted>{metric}</muted>",
                            description:
                              "Tooltip of a point in the main chart. value is a number such as 1,204 or 1m 20s; metric is the name of the number as it follows a value, such as “visitors”; the part in <muted> is grey.",
                          },
                          {
                            value: metric.format(Number(v)),
                            metric: metric.after(Number(v)),
                            muted: (chunks: ReactNode[]) => (
                              <span className="font-normal text-muted-foreground">
                                {chunks}
                              </span>
                            ),
                          }
                        )}
                      </span>
                    )}
                    labelFormatter={(_, p) => {
                      const { start } = p[0].payload
                      return (
                        <>
                          {longLabel(start)}
                          {marks.get(start)?.map((text, i) => (
                            <p key={i} className="max-w-56 text-pretty">
                              {text}
                            </p>
                          ))}
                          {periodOf(start) && (
                            <p className="font-normal text-muted-foreground">
                              {start === focused
                                ? againHint(touch())
                                : chooseHint(unit, touch())}
                            </p>
                          )}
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
                  radius={gaps ? [3, 3, 0, 0] : 0}
                  maxBarSize={48}
                  // A single visitor stays visible next to thousands.
                  minPointSize={(v) => (v ? 2 : 0)}
                  isAnimationActive={false}
                >
                  {points.map((p) => (
                    <Cell
                      key={p.start}
                      fillOpacity={focused && p.start !== focused ? 0.3 : 1}
                    />
                  ))}
                </Bar>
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
        {focus && (
          <p className="mt-2 flex items-center gap-1 text-sm text-muted-foreground">
            <span>
              {t(
                {
                  id: "metricsChart.focus",
                  defaultMessage:
                    "Everything below shows only <b>{period}</b>.",
                  description:
                    "Line under the main chart after a click on one of its bars. period is that bar's time, such as “3 May” or “3 May, 14:00–15:00”; the part in <b> is darker.",
                },
                {
                  period: focus.label,
                  b: (chunks: ReactNode[]) => (
                    <span className="font-medium text-foreground">
                      {chunks}
                    </span>
                  ),
                }
              )}
            </span>
            <Button
              variant="ghost"
              size="icon-xs"
              aria-label={showAll()}
              title={showAll()}
              onClick={() => view.setFocus(null)}
            >
              <XIcon />
            </Button>
          </p>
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

// The start of the point at a place in the chart, if the place is in the plot.
type PointAt = (x: number, y: number) => string | undefined

// Recharts tells onClick the point under the last hover, and on a phone a tap
// moves that one frame after the click. This finds the point under the click.
function FindPoint({ found }: { found: (at: PointAt) => void }) {
  const startAt = useXAxisInverseDataSnapScale()
  const plot = usePlotArea()
  useEffect(() =>
    found((x, y) =>
      startAt &&
      plot &&
      x >= plot.x &&
      x <= plot.x + plot.width &&
      y >= plot.y &&
      y <= plot.y + plot.height
        ? String(startAt(x))
        : undefined
    )
  )
  return null
}

const showAs = (form: "chart" | "table") =>
  t(
    {
      id: "metricsChart.showAs",
      defaultMessage: "Show as {form, select, chart {chart} other {table}}",
      description:
        "Icon button next to the main chart that switches between the chart and a table of its numbers. form is chart or table.",
    },
    { form }
  )

const showOnly = (unit: Unit) =>
  t(
    {
      id: "metricsChart.showOnly",
      defaultMessage:
        "{unit, select, hour {Show only this hour below} day {Show only this day below} week {Show only this week below} other {Show only this month below}}",
      description:
        "Tooltip of a time in the table shown instead of the main chart; clicking it limits the rest of the dashboard to that time, while the chart keeps the whole period. unit is hour, day, week or month.",
    },
    { unit }
  )

const showAll = () =>
  t({
    id: "metricsChart.showAll",
    defaultMessage: "Show the whole period below",
    description:
      "Button with an X beside the line under the main chart, and tooltip of the chosen time in its table: brings the rest of the dashboard back to the whole period.",
  })

// Under the numbers of a point of the chart, on a screen with a mouse or with
// touch.
const chooseHint = (unit: Unit, touch: boolean) =>
  touch
    ? t(
        {
          id: "metricsChart.tapHint",
          defaultMessage:
            "{unit, select, hour {Tap to show only this hour below} day {Tap to show only this day below} week {Tap to show only this week below} other {Tap to show only this month below}}",
          description:
            "Last line of the tooltip of a point in the main chart, on a touch screen. A tap on the point limits the rest of the dashboard to that time; the chart keeps the whole period. unit is hour, day, week or month.",
        },
        { unit }
      )
    : t(
        {
          id: "metricsChart.clickHint",
          defaultMessage:
            "{unit, select, hour {Click to show only this hour below} day {Click to show only this day below} week {Click to show only this week below} other {Click to show only this month below}}",
          description:
            "Last line of the tooltip of a point in the main chart. A click on the point limits the rest of the dashboard to that time; the chart keeps the whole period. unit is hour, day, week or month.",
        },
        { unit }
      )

// Under the numbers of the point chosen already.
const againHint = (touch: boolean) =>
  t(
    {
      id: "metricsChart.againHint",
      defaultMessage:
        "{touch, select, yes {Tap again to show the whole period below} other {Click again to show the whole period below}}",
      description:
        "Last line of the tooltip of the point of the main chart that was clicked: another click brings the rest of the dashboard back to the whole period. touch is yes on a touch screen.",
    },
    { touch: touch ? "yes" : "no" }
  )

const unitName = (unit: Unit) =>
  t(
    {
      id: "metricsChart.unit",
      defaultMessage:
        "{unit, select, hour {Hourly} day {Daily} week {Weekly} other {Monthly}}",
      description:
        "Menu next to the main chart, and its choices: whether the chart shows a point per hour, day, week or month.",
    },
    { unit }
  )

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
            aria-label={t(
              {
                id: "metricsChart.unit.label",
                defaultMessage: "Chart: {unit}",
                description:
                  "Read by screen readers for the menu next to the main chart. unit is such as “Daily” or “Weekly”.",
              },
              { unit: unitName(unit) }
            )}
          />
        }
      >
        {unitName(unit)}
        <ChevronDownIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-32">
        <DropdownMenuRadioGroup
          value={unit}
          onValueChange={(u) => view.setUnit(u as Unit)}
        >
          {units.map((u) => (
            <DropdownMenuRadioItem key={u} value={u}>
              {unitName(u)}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
