import {
  Fragment,
  lazy,
  Suspense,
  use,
  useReducer,
  useState,
  type ReactNode,
} from "react"
import { ChevronRightIcon } from "lucide-react"
import { AnswerPanel } from "@/components/answer-panel"
import { Compare } from "@/components/compare"
import { Boundary } from "@/components/failure"
import { t } from "@/lib/i18n"
import { Look } from "@/lib/look"
import { Goals } from "@/components/goals"
import { Hours } from "@/components/hours"
import { MiniChart } from "@/components/mini-chart"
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
import type { PartKey } from "@/lib/parts"
import {
  change,
  count,
  detailOf,
  duration,
  fieldsOf,
  filterLabel,
  isField,
  nameOf,
  pagesBy,
  percent,
  share,
  type Dimension,
  type Field,
  type Row,
  type Stats,
} from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import { statsURL, type View } from "@/lib/view"
import { nextOpenRow, rowIsOpen } from "@/machines/open-row"

const WorldMap = lazy(() => import("@/components/world-map"))

const head = "h-8 px-2 text-end font-normal text-muted-foreground"
const cell = "w-px px-2 py-0.5 text-end tabular-nums"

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
  // Pages go by the number the owner chose, everything else by visitors.
  const { column, sort } = use(Look)
  const byViews = dim === "page" && sort !== "visitors"
  const rows: Row[] =
    dim === "page"
      ? pagesBy(stats.breakdowns.page ?? [], byViews ? "views" : "visitors")
      : (stats.breakdowns[dim] ?? [])
  const size = (r: Row) => (byViews ? r.views : r.visitors)
  const goal = stats.goals.find((g) => g.id === stats.goal)
  const [all, setAll] = useState(false)
  // A page opens under its row with where its visitors came from, and a
  // source with the pages its visitors read.
  const [open, dispatchOpen] = useReducer(nextOpenRow, { state: "closed" })
  const opens = dim === "page" || dim === "source"
  const reading =
    (isField(dim) || withReading.includes(dim)) && stats.totals.seconds !== null
  // On a phone there is room for one column besides visitors: the one chosen
  // in the settings if this list has it, else the goal, else who finished.
  const has = { goal: !!goal, finished: reading, reading, change: true }
  const narrow = has[column]
    ? column
    : goal
      ? "goal"
      : reading
        ? "finished"
        : null
  const wide = (key: typeof narrow) => (narrow === key ? "" : " max-sm:hidden")
  if (!rows.length) {
    return (
      <p className="py-6 text-sm text-muted-foreground">
        {dim === "event"
          ? t({
              id: "breakdown.noEvents",
              defaultMessage:
                "No events yet. Add data-gocounter-event to a button to count clicks.",
              description:
                "Shown instead of the list of events when there are none. data-gocounter-event is an HTML attribute; do not translate it.",
            })
          : t({
              id: "breakdown.nothing",
              defaultMessage: "Nothing in this period.",
              description:
                "Shown instead of a list, such as of sources or browsers, when it is empty for the chosen period.",
            })}
      </p>
    )
  }
  const max = Math.max(...rows.map(size))
  const shown = all ? rows : rows.slice(0, initial)
  const columns =
    2 + 1 + (dim === "page" ? 1 : 0) + (reading ? 2 : 0) + (goal ? 1 : 0)
  return (
    <>
      <Table>
        <TableHeader className="[&_tr]:border-0">
          <TableRow className="hover:bg-transparent">
            <TableHead className={head + " ps-0 text-start"}>
              <span className="sr-only">{filterLabel(dim)}</span>
            </TableHead>
            {dim === "page" && (
              <TableHead className={head + " max-sm:hidden"}>
                {t({
                  id: "breakdown.views",
                  defaultMessage: "Views",
                  description:
                    "Column head in the list of pages: the number of page views.",
                })}
              </TableHead>
            )}
            <TableHead className={head}>
              {t({
                id: "breakdown.visitors",
                defaultMessage: "Visitors",
                description:
                  "Column head in a list such as of pages or sources: the number of visitors.",
              })}
            </TableHead>
            <TableHead className={head + wide("change")}>
              {t({
                id: "breakdown.change",
                defaultMessage: "Change",
                description:
                  "Column head in a list such as of pages or sources: the change of visitors against the period before, such as +12%.",
              })}
            </TableHead>
            {reading && (
              <>
                <TableHead className={head + wide("reading")}>
                  {t({
                    id: "breakdown.readingTime",
                    defaultMessage: "Reading time",
                    description:
                      "Column head in a list such as of pages or sources: the typical time visitors spent reading, such as 1m 20s.",
                  })}
                </TableHead>
                <TableHead className={head + wide("finished")}>
                  {t({
                    id: "breakdown.finished",
                    defaultMessage: "Finished",
                    description:
                      "Column head in a list such as of pages or sources: the share of readers who reached the end of the page, such as 40%.",
                  })}
                </TableHead>
              </>
            )}
            {goal && (
              <TableHead
                className={head + " max-w-28 truncate" + wide("goal")}
                title={t(
                  {
                    id: "breakdown.goal.hint",
                    defaultMessage:
                      "Share of visitors who reached “{goal}” that day",
                    description:
                      "Tooltip of a column head named after a goal, in a list such as of pages. goal is the goal's name, such as “Signed up”.",
                  },
                  { goal: goal.name }
                )}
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
            const isOpen = opens && rowIsOpen(open, r.value)
            const panel = `inside-${dim}-${r.value}`
            return (
              <Fragment key={r.value}>
                <TableRow
                  data-state={opens ? (isOpen ? "open" : "closed") : undefined}
                  className="group border-0 hover:bg-transparent has-aria-expanded:bg-transparent"
                >
                  <TableCell className="max-w-0 py-0.5 ps-0">
                    <button
                      type="button"
                      title={
                        dim === "source"
                          ? t(
                              {
                                id: "breakdown.sourcePages",
                                defaultMessage:
                                  "Which pages visitors from {source} read",
                                description:
                                  "Tooltip of a source in the list of sources; clicking opens the pages its visitors read. source is such as “Google” or “news.ycombinator.com”.",
                              },
                              { source: name }
                            )
                          : opens
                            ? t(
                                {
                                  id: "breakdown.pageSources",
                                  defaultMessage:
                                    "Where visitors of {page} came from",
                                  description:
                                    "Tooltip of a page in the list of pages; clicking opens where its visitors came from. page is a title or a path such as /blog/.",
                                },
                                { page: title || name }
                              )
                            : t(
                                {
                                  id: "breakdown.filterBy",
                                  defaultMessage: "Filter by {value}",
                                  description:
                                    "Tooltip of a value in a list, such as a source or browser; clicking shows only visits with it. value is such as “Firefox” or “google.com”.",
                                },
                                { value: title ? `${title} ${name}` : name }
                              )
                      }
                      aria-expanded={opens ? isOpen : undefined}
                      aria-controls={isOpen ? panel : undefined}
                      onClick={() =>
                        opens
                          ? dispatchOpen({ type: "toggle", id: r.value })
                          : view.setFilter(dim, r.value)
                      }
                      className="relative flex h-8 w-full cursor-pointer items-center gap-2 overflow-hidden rounded-md px-2 text-start outline-none group-hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                    >
                      <span
                        aria-hidden
                        className="absolute inset-y-0 start-0 rounded-md bg-chart-1/10 dark:bg-chart-1/20"
                        style={{ width: `${(size(r) / max) * 100}%` }}
                      />
                      <span className="relative truncate">{title || name}</span>
                      {title && (
                        <span className="relative min-w-0 shrink-[4] truncate text-muted-foreground max-sm:hidden">
                          {r.value}
                        </span>
                      )}
                      {opens && (
                        <ChevronRightIcon
                          aria-hidden
                          className="relative ms-auto size-4 shrink-0 text-muted-foreground opacity-0 transition-transform group-hover:opacity-100 group-data-[state=open]:rotate-90 group-data-[state=open]:opacity-100 motion-reduce:transition-none rtl:rotate-180 pointer-coarse:opacity-60"
                        />
                      )}
                    </button>
                  </TableCell>
                  {dim === "page" && (
                    <TableCell className={cell + " max-sm:hidden"}>
                      {count(r.views)}
                    </TableCell>
                  )}
                  <TableCell className={cell}>{count(r.visitors)}</TableCell>
                  <TableCell
                    className={cell + " text-muted-foreground" + wide("change")}
                  >
                    {change(r.visitors, r.previous)}
                  </TableCell>
                  {reading && (
                    <>
                      <TableCell className={cell + wide("reading")}>
                        {r.seconds === undefined ? "–" : duration(r.seconds)}
                      </TableCell>
                      <TableCell className={cell + wide("finished")}>
                        {r.finished === undefined ? "–" : percent(r.finished)}
                      </TableCell>
                    </>
                  )}
                  {goal && (
                    <TableCell
                      className={cell + wide("goal")}
                      title={t(
                        {
                          id: "breakdown.goal.of",
                          defaultMessage: "{reached} of {visitors}",
                          description:
                            "Tooltip of a share in the goal column of a list: how many of the row's visitors reached the goal, such as “12 of 340”.",
                        },
                        { reached: r.converted ?? 0, visitors: r.visitors }
                      )}
                    >
                      {share(r.converted ?? 0, r.visitors)}
                    </TableCell>
                  )}
                </TableRow>
                {isOpen && (
                  <TableRow className="border-0 hover:bg-transparent">
                    <TableCell
                      colSpan={columns}
                      className="max-w-0 ps-0 pe-0 pt-1 pb-4"
                    >
                      <Inside
                        id={panel}
                        dim={dim === "page" ? "page" : "source"}
                        value={r.value}
                        view={view}
                      />
                    </TableCell>
                  </TableRow>
                )}
              </Fragment>
            )
          })}
        </TableBody>
      </Table>
      {rows.length > initial && (
        <Button
          variant="ghost"
          size="sm"
          className="-ms-0.5 mt-1 text-muted-foreground"
          aria-expanded={all}
          onClick={() => setAll(!all)}
        >
          {all
            ? t({
                id: "common.showFewer",
                defaultMessage: "Show fewer",
                description:
                  "Button below a shortened list, such as of pages or search terms, that shortens it again.",
              })
            : t(
                {
                  id: "common.showMore",
                  defaultMessage: "Show {count} more",
                  description:
                    "Button below a shortened list, such as of pages or search terms, that shows the rest. count is how many rows are hidden, such as 12.",
                },
                { count: rows.length - initial }
              )}
        </Button>
      )}
    </>
  )
}

// Under a page, where its visitors came from, as GoatCounter shows it; under a
// source, the pages its visitors read. Then the way to everything about it.
function Inside({
  id,
  dim,
  value,
  view,
}: {
  id: string
  dim: "page" | "source"
  value: string
  view: View
}) {
  const inner = dim === "page" ? "source" : "page"
  const filters = view.filters.filter(([key]) => key !== dim)
  const url = statsURL({ ...view, filters: [...filters, [dim, value]] })
  const { answer, retry } = useAnswer<Stats>(url)
  const text =
    dim === "page"
      ? {
          loading: t({
            id: "breakdown.sourcesLoading",
            defaultMessage: "Loading where its visitors came from…",
            description:
              "Shown under a page in the list of pages while the list of where its visitors came from loads.",
          }),
          none: t({
            id: "breakdown.noSources",
            defaultMessage: "No sources in this period.",
            description:
              "Shown under a page in the list of pages when none of its visitors came from elsewhere.",
          }),
          label: t({
            id: "breakdown.pageSources.label",
            defaultMessage: "Where its visitors came from",
            description:
              "Read by screen readers for the list, under a page, of where that page's visitors came from.",
          }),
          only: t({
            id: "common.onlyThisPage",
            defaultMessage: "Show only this page",
            description:
              "Link or button that filters the dashboard to one page.",
          }),
        }
      : {
          loading: t({
            id: "breakdown.pagesLoading",
            defaultMessage: "Loading the pages its visitors read…",
            description:
              "Shown under a source in the list of sources while the list of pages its visitors read loads.",
          }),
          none: t({
            id: "breakdown.noPages",
            defaultMessage: "No pages in this period.",
            description:
              "Shown under a source in the list of sources when its visitors read no page in the period.",
          }),
          label: t({
            id: "breakdown.sourcePages.label",
            defaultMessage: "Pages its visitors read",
            description:
              "Read by screen readers for the list, under a source, of the pages that its visitors read.",
          }),
          only: t({
            id: "common.onlyThisSource",
            defaultMessage: "Show only this source",
            description:
              "Button under a source in the list of sources that filters the dashboard to that source.",
          }),
        }
  return (
    <div
      id={id}
      className="ms-2 grid grid-cols-1 gap-1 border-s-2 border-chart-1/30 ps-4"
    >
      <AnswerPanel
        answer={answer}
        retry={retry}
        loading={text.loading}
        className="py-2"
      >
        {(stats) => {
          const rows = stats.breakdowns[inner] ?? []
          if (!rows.length)
            return (
              <p className="py-2 text-sm text-muted-foreground">{text.none}</p>
            )
          const max = Math.max(...rows.map((r) => r.visitors))
          return (
            <>
              <MiniChart stats={stats} />
              <ul aria-label={text.label} className="mt-2 grid grid-cols-1">
                {rows.slice(0, 8).map((r) => {
                  const name = nameOf(inner, r.value, view.filters, rows)
                  return (
                    <li
                      key={r.value}
                      title={inner === "page" && r.title ? r.value : undefined}
                      className="relative flex h-7 items-center justify-between gap-4 px-2 text-sm"
                    >
                      <span
                        aria-hidden
                        className="absolute inset-y-0.5 start-0 rounded-sm bg-chart-1/10 dark:bg-chart-1/20"
                        style={{ width: `${(r.visitors / max) * 70}%` }}
                      />
                      <span className="relative truncate">
                        {(inner === "page" && r.title) || name}
                      </span>
                      <span className="relative shrink-0 tabular-nums">
                        {count(r.visitors)}
                        <span className="ms-3 inline-block w-10 text-end text-muted-foreground">
                          {share(r.visitors, stats.totals.visitors)}
                        </span>
                      </span>
                    </li>
                  )
                })}
              </ul>
            </>
          )
        }}
      </AnswerPanel>
      <Button
        variant="link"
        size="sm"
        className="justify-self-start px-2"
        onClick={() => view.setFilter(dim, value)}
      >
        {text.only}
      </Button>
    </div>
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
        className="-ms-2.5 max-w-[calc(100%+--spacing(2.5))] scroll-fade-x [scrollbar-width:none] justify-start gap-2 overflow-x-auto"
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

// One part of the page, except the chart.
export function PartPanel({
  part,
  stats,
  view,
  owner,
  reload,
}: {
  part: Exclude<PartKey, "chart">
  stats: Stats
  view: View
  owner: boolean
  reload: () => void
}) {
  const list = (first: Dimension, initial = 7): Panel => {
    const dim = openDetail(first, stats, view)
    return {
      label: plurals[dim],
      content: (
        <Breakdown dim={dim} stats={stats} view={view} initial={initial} />
      ),
    }
  }
  switch (part) {
    case "pages":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.pages",
            defaultMessage: "Pages",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading. The part with the list of pages.",
          })}
          panels={[
            list("page", 10),
            {
              label: t({
                id: "breakdown.tab.firstDays",
                defaultMessage: "First days",
                description:
                  "Tab that looks like a heading above a list or chart on the dashboard. Next to the tab “Pages”; it compares the first days of the newest pages.",
              }),
              content: <Compare key={view.site} stats={stats} view={view} />,
            },
          ]}
        />
      )
    case "fields": {
      // What the site says about its pages, if it says anything.
      const fields = fieldsOf(stats)
      if (!fields.length) return null
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.fields",
            defaultMessage: "Custom fields",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading. The part with lists of custom fields of pages, such as their author.",
          })}
          panels={fields.map((field) => ({
            label: filterLabel(field),
            content: (
              <Breakdown dim={field} stats={stats} view={view} initial={7} />
            ),
          }))}
        />
      )
    }
    case "sources":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.sources",
            defaultMessage: "Where visitors came from",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading.",
          })}
          panels={[
            list("source"),
            list("channel"),
            list("ref"),
            list("campaign"),
          ]}
        />
      )
    case "goals":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.goals",
            defaultMessage: "What visitors did",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading. The part with goals and events.",
          })}
          panels={[
            {
              label: t({
                id: "breakdown.tab.goals",
                defaultMessage: "Goals",
                description:
                  "Tab that looks like a heading above a list or chart on the dashboard.",
              }),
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
      )
    case "devices":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.devices",
            defaultMessage: "What visitors use",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading. The part with devices, browsers and systems.",
          })}
          panels={[list("device"), list("browser"), list("os")]}
        />
      )
    case "places":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.places",
            defaultMessage: "Where visitors are",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading. The part with a map, countries and languages.",
          })}
          panels={[
            {
              label: t({
                id: "breakdown.tab.map",
                defaultMessage: "Map",
                description:
                  "Tab that looks like a heading above a list or chart on the dashboard. A world map of visitors.",
              }),
              content: (
                <Boundary
                  message={t({
                    id: "failure.map",
                    defaultMessage: "The map could not be shown.",
                    description:
                      "Shown when the world map broke while drawing; the button below loads the page again.",
                  })}
                >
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
      )
    case "times":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.times",
            defaultMessage: "When visitors read",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading.",
          })}
          panels={[
            {
              label: t({
                id: "breakdown.tab.busiest",
                defaultMessage: "Busiest times",
                description:
                  "Tab that looks like a heading above a list or chart on the dashboard. A grid of the hours of the week.",
              }),
              content: <Hours hours={stats.hours} />,
            },
          ]}
        />
      )
    case "search":
      if (!owner) return null
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.search",
            defaultMessage: "What visitors searched for",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading. The part with search terms from Google.",
          })}
          panels={[
            {
              label: t({
                id: "breakdown.tab.searchTerms",
                defaultMessage: "Search terms",
                description:
                  "Tab that looks like a heading above a list or chart on the dashboard. What people typed into Google.",
              }),
              content: <SearchTerms view={view} />,
            },
          ]}
        />
      )
    case "speed":
      return (
        <Tabbed
          label={t({
            id: "breakdown.section.speed",
            defaultMessage: "How fast pages are",
            description:
              "Name of a part of the dashboard, read by screen readers; the tabs in it look like its heading.",
          })}
          panels={[
            {
              label: t({
                id: "breakdown.tab.speed",
                defaultMessage: "Page speed",
                description:
                  "Tab that looks like a heading above a list or chart on the dashboard.",
              }),
              content: <Speed stats={stats} view={view} />,
            },
          ]}
        />
      )
  }
}

const plurals: Record<Dimension, string> = {
  page: t({
    id: "breakdown.tab.page",
    defaultMessage: "Pages",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of pages.",
  }),
  channel: t({
    id: "breakdown.tab.channel",
    defaultMessage: "Channels",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of channels. Channels are groups of sources, such as search or social.",
  }),
  source: t({
    id: "breakdown.tab.source",
    defaultMessage: "Sources",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of sources.",
  }),
  ref: t({
    id: "breakdown.tab.ref",
    defaultMessage: "Referring pages",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of referring pages. Pages on other sites that link here.",
  }),
  campaign: t({
    id: "breakdown.tab.campaign",
    defaultMessage: "Campaigns",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of campaigns. Marketing campaigns, from utm_campaign.",
  }),
  entry: t({
    id: "breakdown.tab.entry",
    defaultMessage: "Entry pages",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of entry pages. The first page of a visit.",
  }),
  event: t({
    id: "breakdown.tab.event",
    defaultMessage: "Events",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of events. Clicks and other events the site counts.",
  }),
  detail: t({
    id: "breakdown.tab.detail",
    defaultMessage: "Details",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of details. Details of a source.",
  }),
  country: t({
    id: "breakdown.tab.country",
    defaultMessage: "Countries",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of countries.",
  }),
  region: t({
    id: "breakdown.tab.region",
    defaultMessage: "Regions",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of regions.",
  }),
  lang: t({
    id: "breakdown.tab.lang",
    defaultMessage: "Languages",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of languages.",
  }),
  device: t({
    id: "breakdown.tab.device",
    defaultMessage: "Devices",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of devices. Phone, tablet, desktop and so on.",
  }),
  browser: t({
    id: "breakdown.tab.browser",
    defaultMessage: "Browsers",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of browsers.",
  }),
  browserVersion: t({
    id: "breakdown.tab.versions",
    defaultMessage: "Versions",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of versions of a browser or of an operating system.",
  }),
  os: t({
    id: "breakdown.tab.os",
    defaultMessage: "Systems",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of systems. Operating systems such as Windows or Android.",
  }),
  osVersion: t({
    id: "breakdown.tab.versions",
    defaultMessage: "Versions",
    description:
      "Tab that looks like a heading above a list or chart on the dashboard. A list of versions of a browser or of an operating system.",
  }),
}
