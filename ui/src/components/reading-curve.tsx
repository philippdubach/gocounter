import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from "recharts"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart"
import { percent, type Stats } from "@/lib/stats"

const ticks = [0, 25, 50, 75, 100]

// Where readers of one page stop.
export function ReadingCurve({ depth }: { depth: Stats["depth"] }) {
  if (!depth) return null
  const half = depth.findLast((d) => d.share >= 0.5)!
  const end = depth.findLast((d) => d.percent <= 90)!
  return (
    <section aria-labelledby="curve">
      <h2 id="curve" className="mb-1 text-base font-semibold">
        How far people read
      </h2>
      <p className="mb-4 text-sm text-muted-foreground">
        {half.percent >= 100
          ? "At least half of the readers reach the end."
          : `Half of the readers get ${half.percent}% of the way.`}{" "}
        {percent(end.share)} see nine tenths of it.
      </p>
      <ChartContainer
        config={{ share: { label: "Readers", color: "var(--chart-1)" } }}
        className="aspect-auto h-48 w-full"
      >
        <AreaChart
          data={depth}
          margin={{ top: 8, right: 16, bottom: 0, left: 0 }}
          title="Share of readers by how far they got"
        >
          <CartesianGrid vertical={false} />
          <XAxis
            dataKey="percent"
            type="number"
            domain={[0, 100]}
            ticks={ticks}
            tick={{ fill: "var(--muted-foreground)" }}
            tickLine={false}
            axisLine={false}
            tickMargin={10}
            tickFormatter={(v: number) => (v === 0 ? "Top" : `${v}%`)}
          />
          <YAxis
            width="auto"
            domain={[0, 1]}
            ticks={[0, 0.5, 1]}
            tick={{ fill: "var(--muted-foreground)" }}
            tickLine={false}
            axisLine={false}
            tickFormatter={percent}
          />
          <ChartTooltip
            cursor={{ stroke: "var(--muted-foreground)", strokeWidth: 1 }}
            isAnimationActive={false}
            content={
              <ChartTooltipContent
                className="bg-popover"
                formatter={(v) => (
                  <span className="text-sm font-semibold text-foreground tabular-nums">
                    {percent(Number(v))}{" "}
                    <span className="font-normal text-muted-foreground">
                      of readers
                    </span>
                  </span>
                )}
                labelFormatter={(_, p) =>
                  `${p[0].payload.percent}% of the article or more`
                }
              />
            }
          />
          <Area
            dataKey="share"
            type="linear"
            stroke="var(--color-share)"
            strokeWidth={2}
            fill="var(--color-share)"
            fillOpacity={0.08}
            isAnimationActive={false}
            dot={false}
            activeDot={{ r: 5, strokeWidth: 2, stroke: "var(--background)" }}
          />
        </AreaChart>
      </ChartContainer>
    </section>
  )
}
