import { use, type ReactNode } from "react"
import { ArrowUpRightIcon, XIcon } from "lucide-react"
import { PageMenu } from "@/components/page-menu"
import { Button } from "@/components/ui/button"
import {
  dayMonth,
  filterLabel,
  nameOf,
  pagesBy,
  parseDay,
  percent,
  type Stats,
} from "@/lib/stats"
import { formats, language, t } from "@/lib/i18n"
import { Look } from "@/lib/look"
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

// Chinese puts no space after a full stop.
const gap = language().code === "zh-CN" ? "" : " "

const strong = (chunks: ReactNode[]) => (
  <span className="text-foreground">{chunks}</span>
)

// The first sentence: the visitors, and how they compare with the period
// before.
function visitorsSentence(now: number, before: number, period: View["period"]) {
  const values = {
    visitors: now,
    period: period.phrase,
    before: period.before,
    strong,
  }
  if (!before)
    return t(
      {
        id: "summary.visitors",
        defaultMessage:
          "<strong>{visitors, plural, one {# visitor} other {# visitors}}</strong> {period}.",
        description:
          "The first sentence above the chart. Text in <strong> stands out. period is a phrase such as “in the last 30 days” or “today”; before is one such as “the 30 days before” or “by this time yesterday”.",
      },
      values
    )
  const p = Math.round(((now - before) / before) * 100)
  if (Math.abs(p) < 3)
    return t(
      {
        id: "summary.visitors.same",
        defaultMessage:
          "<strong>{visitors, plural, one {# visitor} other {# visitors}}</strong> {period}, about the same as {before}.",
        description:
          "The first sentence above the chart. Text in <strong> stands out. period is a phrase such as “in the last 30 days” or “today”; before is one such as “the 30 days before” or “by this time yesterday”.",
      },
      values
    )
  if (p >= 200) {
    const times = Math.round((now / before) * 10) / 10
    return t(
      {
        id: "summary.visitors.times",
        defaultMessage:
          "<strong>{visitors, plural, one {# visitor} other {# visitors}}</strong> {period}, {times} times as many as {before}.",
        description:
          "The first sentence above the chart. Text in <strong> stands out. period is a phrase such as “in the last 30 days” or “today”; before is one such as “the 30 days before” or “yesterday by this time”. times is a number such as 2.5 or 14.",
      },
      {
        ...values,
        times: formats().formatNumber(times >= 10 ? Math.round(times) : times),
      }
    )
  }
  const change = percent(Math.abs(p) / 100)
  return p > 0
    ? t(
        {
          id: "summary.visitors.more",
          defaultMessage:
            "<strong>{visitors, plural, one {# visitor} other {# visitors}}</strong> {period}, {change} more than {before}.",
          description:
            "The first sentence above the chart. Text in <strong> stands out. period is a phrase such as “in the last 30 days” or “today”; before is one such as “the 30 days before” or “yesterday by this time”. change is a percentage such as 34%.",
        },
        { ...values, change }
      )
    : t(
        {
          id: "summary.visitors.fewer",
          defaultMessage:
            "<strong>{visitors, plural, one {# visitor} other {# visitors}}</strong> {period}, {change} fewer than {before}.",
          description:
            "The first sentence above the chart. Text in <strong> stands out. period is a phrase such as “in the last 30 days” or “today”; before is one such as “the 30 days before” or “yesterday by this time”. change is a percentage such as 34%.",
        },
        { ...values, change }
      )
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
  // The first page of the list below, in the order the owner chose.
  const { sort } = use(Look)
  const top =
    page === undefined &&
    pagesBy(breakdowns.page, sort === "visitors" ? "visitors" : "views")[0]
  const peak = series.reduce((a, b) => (b.visitors > a.visitors ? b : a))
  const typical = series.map((p) => p.visitors).sort((a, b) => a - b)[
    Math.floor(series.length / 2)
  ]
  const peakDay = peak.start.slice(0, 10)
  const spike =
    unit === "day" && peak.visitors >= 20 && peak.visitors >= typical * 2

  const heading = (
    <h1 className="sr-only">
      {t(
        {
          id: "summary.heading",
          defaultMessage: "Statistics for {site}",
          description:
            "Heading for screen readers. site is a domain such as example.com.",
        },
        { site: view.site }
      )}
    </h1>
  )
  // Nothing to see, so nothing that takes up room either.
  if (words === "hidden" && view.filters.length === 0) return heading

  return (
    <div>
      {view.filters.length > 0 && (
        <ul
          aria-label={t({
            id: "summary.filters",
            defaultMessage: "Filters",
            description:
              "Name of the list of filters that are on, for screen readers.",
          })}
          className="mb-5 flex flex-wrap gap-1.5"
        >
          {view.filters.map(([key, value]) => {
            const text = nameOf(key, value, view.filters, breakdowns.region)
            return (
              <li key={key} className="max-w-full">
                <Button
                  variant="secondary"
                  size="sm"
                  className="max-w-full font-normal"
                  aria-label={t(
                    {
                      id: "summary.removeFilter",
                      defaultMessage: "Remove filter: {filter} {value}",
                      description:
                        "Button that removes one filter, for screen readers. filter is its name, such as “Country”, value what it keeps, such as “Germany”.",
                    },
                    { filter: filterLabel(key), value: text }
                  )}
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
                {t({
                  id: "summary.clearFilters",
                  defaultMessage: "Clear filters",
                  description: "Button that removes all filters at once.",
                })}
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
                aria-label={t({
                  id: "common.newTab",
                  defaultMessage: "Opens in a new tab",
                  description: "For screen readers, on an icon beside a link.",
                })}
                className="ms-1 inline size-5 text-muted-foreground rtl:-scale-x-100"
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
          {visitorsSentence(totals.visitors, previous.visitors, view.period)}
          {source && (
            <>
              {gap}
              {t(
                {
                  id: "summary.source",
                  defaultMessage:
                    "<fact>{source}</fact> sent the most, {visitors, plural, one {# visitor} other {# visitors}}.",
                  description:
                    "Follows the first sentence above the chart. source is a site such as google.com or a newsletter; the link shows only its visitors.",
                },
                {
                  source: source.value,
                  visitors: source.visitors,
                  fact: (chunks: ReactNode[]) => (
                    <Fact
                      label={t(
                        {
                          id: "summary.source.link",
                          defaultMessage: "Show only visitors from {source}",
                          description:
                            "Tooltip of the link on a source in the sentence above the chart.",
                        },
                        { source: source.value }
                      )}
                      params={{ "f.source": source.value }}
                      onFollow={() => view.setFilter("source", source.value)}
                    >
                      {chunks}
                    </Fact>
                  ),
                }
              )}
            </>
          )}
          {top && (
            <>
              {gap}
              {t(
                {
                  id: "summary.top",
                  defaultMessage:
                    "The most visited page was <fact>{page}</fact>.",
                  description:
                    "In the sentences above the chart. page is the title of a page; the link shows only that page.",
                },
                {
                  page: top.title || top.value,
                  fact: (chunks: ReactNode[]) => (
                    <Fact
                      label={t({
                        id: "common.onlyThisPage",
                        defaultMessage: "Show only this page",
                        description:
                          "Link or button that filters the dashboard to one page.",
                      })}
                      params={{ "f.page": top.value }}
                      onFollow={() => view.setFilter("page", top.value)}
                    >
                      {chunks}
                    </Fact>
                  ),
                }
              )}
            </>
          )}
          {spike && (
            <>
              {gap}
              {t(
                {
                  id: "summary.peak",
                  defaultMessage:
                    "Traffic peaked on <fact>{day}</fact>, with {visitors, plural, one {# visitor} other {# visitors}}.",
                  description:
                    "In the sentences above the chart, when one day had at least twice the usual visitors. day is a date such as “3 May”; the link shows only that day.",
                },
                {
                  day: dayMonth(parseDay(peakDay)),
                  visitors: peak.visitors,
                  fact: (chunks: ReactNode[]) => (
                    <Fact
                      label={t({
                        id: "summary.peak.link",
                        defaultMessage: "Show only this day",
                        description:
                          "Tooltip of the link on a day in the sentence above the chart.",
                      })}
                      params={{ from: peakDay, to: peakDay }}
                      onFollow={() => view.setDates(peakDay, peakDay)}
                    >
                      {chunks}
                    </Fact>
                  ),
                }
              )}
            </>
          )}
        </p>
      )}
    </div>
  )
}
