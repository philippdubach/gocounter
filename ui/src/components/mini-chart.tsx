import { use, type ReactNode } from "react"
import { Area, AreaChart, Bar, BarChart, XAxis, YAxis } from "recharts"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart"
import { ChartStyle } from "@/lib/chart-style"
import { t } from "@/lib/i18n"
import { metrics, pointLabel, pointsOf, type Stats } from "@/lib/stats"

// Visitors over the period, small: under an opened page or source. It is drawn
// like the main chart, without a scale; a point tells its number.
export function MiniChart({ stats }: { stats: Stats }) {
  const { style, gaps } = use(ChartStyle)
  const { unit } = stats
  const metric = metrics[0]
  const points = pointsOf(stats, metric.key)
  const measured = points.filter((p) => p.value !== null)
  if (points.length < 2) return null
  const bars = style === "bars"
  const Chart = bars ? BarChart : AreaChart
  return (
    <ChartContainer
      config={{ value: { label: metric.label, color: "var(--chart-1)" } }}
      className="aspect-auto h-24 w-full"
    >
      <Chart
        barCategoryGap={gaps ? "10%" : 0}
        data={points}
        margin={{ top: 4, right: 8, bottom: 0, left: 8 }}
        title={t(
          {
            id: "metricsChart.title",
            defaultMessage:
              "{metric} per {unit, select, hour {hour} day {day} week {week} other {month}}",
            description:
              "Title of the main chart, for screen readers. metric is a name such as “Visitors” or “Reading time”; unit is hour, day, week or month.",
          },
          { metric: metric.label, unit }
        )}
      >
        <XAxis
          dataKey="start"
          tick={{ fill: "var(--muted-foreground)", fontSize: 11 }}
          tickLine={false}
          axisLine={{ stroke: "var(--border)" }}
          tickMargin={6}
          minTickGap={40}
          interval="equidistantPreserveStart"
          tickFormatter={(s: string) => pointLabel(s, unit, false)}
        />
        <YAxis hide allowDecimals={false} />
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
              labelFormatter={(_, p) =>
                pointLabel(p[0].payload.start, unit, true)
              }
            />
          }
        />
        {bars ? (
          <Bar
            dataKey="value"
            fill="var(--color-value)"
            radius={gaps ? [2, 2, 0, 0] : 0}
            maxBarSize={48}
            minPointSize={(v) => (v ? 2 : 0)}
            isAnimationActive={false}
          />
        ) : (
          <Area
            dataKey="value"
            type="linear"
            stroke="var(--color-value)"
            strokeWidth={1.5}
            strokeLinejoin="round"
            fill="var(--color-value)"
            fillOpacity={0.08}
            isAnimationActive={false}
            dot={measured.length === 1 ? { r: 3, fillOpacity: 1 } : false}
            activeDot={{ r: 4, strokeWidth: 2, stroke: "var(--background)" }}
          />
        )}
      </Chart>
    </ChartContainer>
  )
}
