import type { ReactNode } from "react"
import { Plot } from "@/components/plot"
import { t } from "@/lib/i18n"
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
        {t({
          id: "readingCurve.heading",
          defaultMessage: "How far people read",
          description:
            "Heading of a chart, shown for one page, of how far down the page its readers scrolled.",
        })}
      </h2>
      <p className="mb-4 text-sm text-muted-foreground">
        {half.percent >= 100
          ? t({
              id: "readingCurve.halfReachEnd",
              defaultMessage: "At least half of the readers reach the end.",
              description:
                "First sentence below “How far people read”, about one page.",
            })
          : t(
              {
                id: "readingCurve.half",
                defaultMessage: "Half of the readers get {percent} of the way.",
                description:
                  "First sentence below “How far people read”, about one page. percent is how far down the page, such as “60%”.",
              },
              { percent: percent(half.percent / 100) }
            )}{" "}
        {t(
          {
            id: "readingCurve.nineTenths",
            defaultMessage: "{share} see nine tenths of it.",
            description:
              "Second sentence below “How far people read”. share is the share of readers who scrolled to 90% of the page, such as “35%”.",
          },
          { share: percent(end.share) }
        )}
      </p>
      <Plot
        className="h-48 w-full"
        title={t({
          id: "readingCurve.title",
          defaultMessage: "Share of readers by how far they got",
          description:
            "Title of the chart of how far people read, for screen readers.",
        })}
        form="area"
        series={[
          {
            key: "share",
            color: "var(--chart-1)",
            values: depth.map((d) => d.share),
          },
        ]}
        x={{
          at: depth.map((d) => d.percent / 100),
          ticks: ticks.map((v) => ({
            at: v / 100,
            label:
              v === 0
                ? t({
                    id: "readingCurve.top",
                    defaultMessage: "Top",
                    description:
                      "Label on the horizontal axis of the chart of how far people read, at 0%: the top of the page. The other labels are 25%, 50% and so on.",
                  })
                : percent(v / 100),
          })),
        }}
        y={{ format: percent, ticks: [0, 0.5, 1] }}
        tip={(i) => (
          <>
            <div className="font-medium">
              {t(
                {
                  id: "readingCurve.point",
                  defaultMessage: "{percent} of the article or more",
                  description:
                    "Heading of the tooltip in the chart of how far people read. percent is how far down the page, such as “40%”.",
                },
                { percent: percent(depth[i].percent / 100) }
              )}
            </div>
            <span className="text-sm font-semibold text-foreground tabular-nums">
              {t(
                {
                  id: "readingCurve.ofReaders",
                  defaultMessage: "{share} <muted>of readers</muted>",
                  description:
                    "Tooltip in the chart of how far people read. share is a percentage such as “42%”; the part in <muted> is grey.",
                },
                {
                  share: percent(depth[i].share),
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
    </section>
  )
}
