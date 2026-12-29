import { use, type ReactNode } from "react"
import { Plot } from "@/components/plot"
import { Look } from "@/lib/look"
import { t } from "@/lib/i18n"
import { metrics, pointLabels, pointsOf, type Stats } from "@/lib/stats"

// Visitors over the period, small: under an opened page or source. It is drawn
// like the main chart, without a scale; a point tells its number.
export function MiniChart({ stats }: { stats: Stats }) {
  const { style, gaps } = use(Look)
  const { unit } = stats
  const metric = metrics[0]
  const points = pointsOf(stats, metric.key)
  const shortLabel = pointLabels(unit, false)
  const longLabel = pointLabels(unit, true)
  if (points.length < 2) return null
  return (
    <Plot
      small
      className="h-24 w-full"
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
      form={style === "bars" ? (gaps ? "bars" : "joined") : "area"}
      series={[
        {
          key: metric.key,
          color: "var(--chart-1)",
          values: points.map((p) => p.value),
        },
      ]}
      x={{ label: (i) => shortLabel(points[i].start) }}
      tip={(i) => (
        <>
          <div className="font-medium">{longLabel(points[i].start)}</div>
          <span className="text-sm font-semibold text-foreground tabular-nums">
            {t(
              {
                id: "metricsChart.point",
                defaultMessage: "{value} <muted>{metric}</muted>",
                description:
                  "Tooltip of a point in the main chart. value is a number such as 1,204 or 1m 20s; metric is the name of the number as it follows a value, such as “visitors”; the part in <muted> is grey.",
              },
              {
                value: metric.format(points[i].value ?? 0),
                metric: metric.after(points[i].value ?? 0),
                muted: (chunks: ReactNode[]) => (
                  <span className="font-normal text-muted-foreground">
                    {chunks}
                  </span>
                ),
              }
            )}
          </span>
        </>
      )}
    />
  )
}
