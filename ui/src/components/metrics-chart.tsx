import { useMemo, useState } from "react"
import { ChartSplineIcon, TableIcon } from "lucide-react"
import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from "recharts"
import { Button } from "@/components/ui/button"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart"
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
  metrics,
  pointLabel,
  type MetricKey,
  type Stats,
} from "@/lib/stats"

export function MetricsChart({ stats }: { stats: Stats }) {
  const [key, setKey] = useState<MetricKey>("visitors")
  const [form, setForm] = useState<"chart" | "table">("chart")
  const { totals, previous, unit } = stats
  const metric = metrics.find((m) => m.key === key)!
  const counts = key === "visitors" || key === "views"
  const tick = counts ? compact : metric.format

  // Hours and days that have not happened yet are gaps, not zeros.
  const points = useMemo(() => {
    const now = new Date()
    return stats.series.map((p) => ({
      start: p.start,
      value: new Date(p.start) > now ? null : p[key],
    }))
  }, [stats, key])
  const measured = points.filter((p) => p.value !== null)
  const shown = measured.length === 0 ? "empty" : form
  const other = form === "chart" ? "table" : "chart"

  return (
    <Tabs
      value={key}
      onValueChange={(v) => setKey(v as MetricKey)}
      className="gap-5"
    >
      <TabsList
        variant="line"
        aria-label="Metric shown in the chart"
        className="-mx-2 grid w-[calc(100%+1rem)] grid-cols-2 gap-1 p-0 group-data-horizontal/tabs:h-auto sm:flex sm:justify-start"
      >
        {metrics.map((m) => {
          const now = totals[m.key]
          const before = previous[m.key]
          const note =
            m.key === "visitors" || m.key === "views"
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
                    className="h-auto flex-col items-start gap-0.5 rounded-lg px-2 py-2 group-data-horizontal/tabs:after:hidden hover:bg-muted sm:flex-none sm:pr-6 group-data-[variant=line]/tabs-list:data-active:bg-muted dark:group-data-[variant=line]/tabs-list:data-active:bg-muted"
                  />
                }
              >
                <span className="text-[0.8125rem] font-normal text-muted-foreground">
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
        <Button
          variant="ghost"
          size="icon-sm"
          className="ml-auto self-end text-muted-foreground max-sm:justify-self-end"
          aria-label={`Show as ${other}`}
          title={`Show as ${other}`}
          onClick={() => setForm(other)}
        >
          {other === "chart" ? <ChartSplineIcon /> : <TableIcon />}
        </Button>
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
            <AreaChart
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
              <ChartTooltip
                cursor={{ stroke: "var(--muted-foreground)", strokeWidth: 1 }}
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
                    labelFormatter={(_, p) =>
                      pointLabel(p[0].payload.start, unit, true)
                    }
                  />
                }
              />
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
            </AreaChart>
          </ChartContainer>
        )}
      </TabsContent>
    </Tabs>
  )
}
