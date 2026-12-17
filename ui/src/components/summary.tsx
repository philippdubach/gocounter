import type { ReactNode } from "react"
import { ArrowUpRightIcon, XIcon } from "lucide-react"
import { PageMenu } from "@/components/page-menu"
import { Button } from "@/components/ui/button"
import {
  count,
  dayMonth,
  filterLabel,
  nameOf,
  parseDay,
  type Stats,
} from "@/lib/stats"
import { hrefWith, type View } from "@/lib/view"
import type { Settings } from "@/machines/session"

// A fact in the sentence. Following it narrows the view to that fact.
function Fact({
  children,
  label,
  params,
  onFollow,
}: {
  children: ReactNode
  label: string
  params: Record<string, string>
  onFollow: () => void
}) {
  return (
    <a
      href={hrefWith(params)}
      title={label}
      onClick={(e) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey) return
        e.preventDefault()
        onFollow()
      }}
      className="rounded-sm text-foreground underline decoration-input decoration-2 underline-offset-[5px] transition-colors outline-none hover:decoration-chart-1 focus-visible:ring-3 focus-visible:ring-ring/50"
    >
      {children}
    </a>
  )
}

function compare(now: number, before: number, than: string) {
  if (!before) return null
  const p = Math.round(((now - before) / before) * 100)
  if (Math.abs(p) < 3) return `, about the same as ${than}`
  if (p >= 200) {
    const times = Math.round((now / before) * 10) / 10
    return `, ${times >= 10 ? Math.round(times) : times} times as many as ${than}`
  }
  return `, ${Math.abs(p)}% ${p > 0 ? "more" : "fewer"} than ${than}`
}

export function Summary({
  stats,
  view,
  owner,
  words,
}: {
  stats: Stats
  view: View
  owner: boolean
  words: Settings["summary"]
}) {
  const { totals, previous, breakdowns, series, unit } = stats
  const filter = new Map(view.filters)
  const page = filter.get("page")
  const pageTitle = breakdowns.page[0]?.title

  const source = !filter.has("source") && breakdowns.source.find((r) => r.value)
  const top = page === undefined && breakdowns.page[0]
  const peak = series.reduce((a, b) => (b.visitors > a.visitors ? b : a))
  const typical = series.map((p) => p.visitors).sort((a, b) => a - b)[
    Math.floor(series.length / 2)
  ]
  const peakDay = peak.start.slice(0, 10)
  const spike =
    unit === "day" && peak.visitors >= 20 && peak.visitors >= typical * 2

  const heading = <h1 className="sr-only">Statistics for {view.site}</h1>
  // Nothing to see, so nothing that takes up room either.
  if (words === "hidden" && view.filters.length === 0) return heading

  return (
    <div>
      {view.filters.length > 0 && (
        <ul aria-label="Filters" className="mb-5 flex flex-wrap gap-1.5">
          {view.filters.map(([key, value]) => {
            const text = nameOf(key, value, view.filters, breakdowns.region)
            return (
              <li key={key} className="max-w-full">
                <Button
                  variant="secondary"
                  size="sm"
                  className="max-w-full font-normal"
                  aria-label={`Remove filter: ${filterLabel(key)} ${text}`}
                  onClick={() => view.removeFilter(key)}
                >
                  <span className="text-muted-foreground">
                    {filterLabel(key)}
                  </span>
                  <span className="truncate font-medium">{text}</span>
                  <XIcon className="text-muted-foreground" />
                </Button>
              </li>
            )
          })}
          {view.filters.length > 1 && (
            <li>
              <Button
                variant="ghost"
                size="sm"
                className="text-muted-foreground"
                onClick={view.clearFilters}
              >
                Clear all
              </Button>
            </li>
          )}
        </ul>
      )}

      {page !== undefined ? (
        <div className="mb-2 flex items-start gap-1">
          <h1 className="min-w-0 text-2xl leading-tight font-semibold tracking-tight text-balance wrap-anywhere sm:text-3xl">
            <a
              href={`https://${view.site}${page}`}
              target="_blank"
              rel="noreferrer"
              className="rounded-sm outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"
            >
              {pageTitle || page}
              <ArrowUpRightIcon
                aria-label="Opens the page"
                className="ml-1 inline size-5 text-muted-foreground"
              />
            </a>
          </h1>
          {owner && <PageMenu key={page} page={page} view={view} />}
        </div>
      ) : (
        heading
      )}

      {words === "shown" && (
        <p className="max-w-3xl text-xl leading-normal font-medium tracking-tight text-pretty text-muted-foreground sm:text-2xl sm:leading-normal">
          <span className="text-foreground">
            {count(totals.visitors)}{" "}
            {totals.visitors === 1 ? "visitor" : "visitors"}
          </span>{" "}
          {view.period.phrase}
          {compare(totals.visitors, previous.visitors, view.period.before)}.
          {source && (
            <>
              {" "}
              <Fact
                label={`Show only visitors from ${source.value}`}
                params={{ "f.source": source.value }}
                onFollow={() => view.setFilter("source", source.value)}
              >
                {source.value}
              </Fact>{" "}
              sent the most, {count(source.visitors)}.
            </>
          )}
          {top && (
            <>
              {" "}
              The most visited page was{" "}
              <Fact
                label="Show only this page"
                params={{ "f.page": top.value }}
                onFollow={() => view.setFilter("page", top.value)}
              >
                {top.title || top.value}
              </Fact>
              .
            </>
          )}
          {spike && (
            <>
              {" "}
              Traffic peaked on{" "}
              <Fact
                label="Show only this day"
                params={{ from: peakDay, to: peakDay }}
                onFollow={() => view.setDates(peakDay, peakDay)}
              >
                {dayMonth(parseDay(peakDay))}
              </Fact>
              , with {count(peak.visitors)} visitors.
            </>
          )}
        </p>
      )}
    </div>
  )
}
