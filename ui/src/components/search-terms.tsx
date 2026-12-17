import { ChevronRightIcon } from "lucide-react"
import { Fragment, useState, type ReactNode } from "react"
import { AnswerPanel } from "@/components/answer-panel"
import { Button } from "@/components/ui/button"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { t } from "@/lib/i18n"
import { count, locale, share } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import { hrefWith, type View } from "@/lib/view"

type Term = {
  term: string
  clicks: number
  impressions: number
  position: number
}
// week is set if the period is too short and too new for Google: the terms are
// of these days instead.
type Found = {
  connected: boolean
  terms: Term[]
  week?: { from: string; to: string }
}

type Page = {
  page: string
  own: boolean // Of this site, so the dashboard can show it alone.
  title?: string
  clicks: number
  impressions: number
  position: number
}

const head = "h-8 px-2 text-end font-normal text-muted-foreground"
const cell = "w-px px-2 py-1.5 text-end tabular-nums"
const initial = 7
const place = new Intl.NumberFormat(locale, {
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
})

const days = new Intl.DateTimeFormat(locale, {
  day: "numeric",
  month: "short",
  timeZone: "UTC",
})

// What people typed into Google, from Search Console. Google can narrow it to a
// page or a country, not to the other filters.
export function SearchTerms({ view }: { view: View }) {
  const { site, period, filters } = view
  const q = new URLSearchParams({ site, from: period.from, to: period.to })
  for (const [key, value] of filters)
    if (key === "page" || key === "country") q.set(key, value)
  const ignored = filters.some(([k]) => k !== "page" && k !== "country")
  const { answer, retry } = useAnswer<Found>("/api/search?" + q)
  return (
    <AnswerPanel
      answer={answer}
      retry={retry}
      loading={t({
        id: "searchTerms.loading",
        defaultMessage: "Asking Google…",
        description:
          "Shown while the panel of search terms waits for Google Search Console.",
      })}
    >
      {(found) => (
        <Terms
          found={found}
          ignored={ignored}
          view={view}
          pagesOf={(term) =>
            "/api/search/pages?" + q + "&" + new URLSearchParams({ term })
          }
          openSettings={() => view.openSettings("search-console")}
        />
      )}
    </AnswerPanel>
  )
}

type Content = "notConnected" | "nothing" | "terms"

const contentOf = ({ connected, terms }: Found): Content =>
  !connected ? "notConnected" : terms.length ? "terms" : "nothing"

const says = (content: Exclude<Content, "terms">, openSettings: () => void) => {
  switch (content) {
    case "notConnected":
      return t(
        {
          id: "searchTerms.connect",
          defaultMessage:
            "Connect Google Search Console in <link>Settings</link> to see what people searched for.",
          description:
            "Shown in the panel of search terms when Google Search Console is not set up. The link opens the settings page at that section.",
        },
        {
          link: (chunks: ReactNode[]) => (
            <a
              href={hrefWith({ screen: "settings" }) + "#search-console"}
              onClick={(e) => {
                if (e.metaKey || e.ctrlKey || e.shiftKey) return
                e.preventDefault()
                openSettings()
              }}
              className="underline underline-offset-4 hover:text-foreground"
            >
              {chunks}
            </a>
          ),
        }
      )
    case "nothing":
      return t({
        id: "searchTerms.nothing",
        defaultMessage:
          "Google has no search terms for this. Its numbers are two to three days behind.",
        description:
          "Shown in the panel of search terms when Google has none for the chosen period and filters.",
      })
  }
}

function Terms({
  found,
  ignored,
  view,
  pagesOf,
  openSettings,
}: {
  found: Found
  ignored: boolean
  view: View
  pagesOf: (term: string) => string // Address to ask for them.
  openSettings: () => void
}) {
  const [all, setAll] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  const content = contentOf(found)
  const week = found.week && (
    <p className="text-sm text-muted-foreground">
      {t(
        {
          id: "searchTerms.week",
          defaultMessage: "Latest week from Google, {days}",
          description:
            "Line above the search terms when the chosen period, such as today, is too new for Google. The terms are of its latest seven days instead. days is their range, such as Dec 8 – 14.",
        },
        {
          days: days.formatRange(
            new Date(found.week.from),
            new Date(found.week.to)
          ),
        }
      )}
    </p>
  )
  if (content !== "terms")
    return (
      <>
        {week}
        <p
          data-state={content}
          className="py-6 text-sm text-pretty text-muted-foreground"
        >
          {says(content, openSettings)}
        </p>
      </>
    )
  const { terms } = found
  return (
    <>
      {week}
      <Table>
        <TableHeader className="[&_tr]:border-0">
          <TableRow className="hover:bg-transparent">
            <TableHead className={head + " ps-2 text-start"}>
              <span className="sr-only">
                {t({
                  id: "searchTerms.term",
                  defaultMessage: "Term",
                  description:
                    "Column head of the search terms, read by screen readers only. A term is what someone typed into Google.",
                })}
              </span>
            </TableHead>
            <TableHead className={head}>
              {t({
                id: "searchTerms.clicks",
                defaultMessage: "Clicks",
                description:
                  "Column head in the table of search terms: how often people clicked the result in Google.",
              })}
            </TableHead>
            <TableHead
              className={head}
              title={t({
                id: "searchTerms.clicked.hint",
                defaultMessage: "Of those who saw the result",
                description:
                  "Tooltip of the column head “Clicked” in the table of search terms.",
              })}
            >
              {t({
                id: "searchTerms.clicked",
                defaultMessage: "Click rate",
                description:
                  "Column head in the table of search terms: the share of those who saw the result in Google and clicked it, such as 4%.",
              })}
            </TableHead>
            <TableHead
              className={head}
              title={t({
                id: "searchTerms.place.hint",
                defaultMessage: "Average position in the results",
                description:
                  "Tooltip of the column head “Position” in the table of search terms.",
              })}
            >
              {t({
                id: "searchTerms.place",
                defaultMessage: "Position",
                description:
                  "Column head in the table of search terms: the average position of the result in Google, such as 3.2.",
              })}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {(all ? terms : terms.slice(0, initial)).map((term) => {
            const isOpen = open === term.term
            const panel = `pages-of-${term.term}`
            const about = t(
              {
                id: "searchTerms.pages",
                defaultMessage: "Pages Google listed for “{term}”",
                description:
                  "Tooltip of a search term; clicking opens the list of pages of the site that Google showed for it. Also read by screen readers for that list. term is what someone typed into Google.",
              },
              { term: term.term }
            )
            return (
              <Fragment key={term.term}>
                <TableRow
                  data-state={isOpen ? "open" : "closed"}
                  className="group border-0 hover:bg-transparent has-aria-expanded:bg-transparent"
                >
                  <TableCell className="max-w-0 py-0.5 ps-0">
                    <button
                      type="button"
                      title={about}
                      aria-expanded={isOpen}
                      aria-controls={isOpen ? panel : undefined}
                      onClick={() => setOpen(isOpen ? null : term.term)}
                      className="flex min-h-8 w-full items-center gap-2 rounded-md px-2 py-1 text-start whitespace-normal outline-none group-hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                    >
                      <span className="line-clamp-2 wrap-anywhere group-data-[state=open]:line-clamp-none">
                        {term.term}
                      </span>
                      <ChevronRightIcon
                        aria-hidden
                        className="ms-auto size-4 shrink-0 text-muted-foreground opacity-0 transition-transform group-hover:opacity-100 group-data-[state=open]:rotate-90 group-data-[state=open]:opacity-100 motion-reduce:transition-none rtl:rotate-180 pointer-coarse:opacity-60"
                      />
                    </button>
                  </TableCell>
                  <TableCell className={cell}>{count(term.clicks)}</TableCell>
                  <TableCell
                    className={cell}
                    title={t(
                      {
                        id: "searchTerms.shown",
                        defaultMessage:
                          "Shown {times, plural, one {# time} other {# times}}",
                        description:
                          "Tooltip of a share in the column “Clicked”: how often Google showed the result, such as 1,250 times.",
                      },
                      { times: term.impressions }
                    )}
                  >
                    {share(term.clicks, term.impressions)}
                  </TableCell>
                  <TableCell className={cell}>
                    {place.format(term.position)}
                  </TableCell>
                </TableRow>
                {isOpen && (
                  <TableRow className="border-0 hover:bg-transparent">
                    <TableCell
                      colSpan={4}
                      className="max-w-0 ps-0 pe-0 pt-1 pb-4 whitespace-normal"
                    >
                      <Pages
                        id={panel}
                        label={about}
                        url={pagesOf(term.term)}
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
      {terms.length > initial && (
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
                { count: terms.length - initial }
              )}
        </Button>
      )}
      <p className="mt-2 px-2 text-xs text-muted-foreground">
        {ignored
          ? t({
              id: "searchTerms.sourceIgnored",
              defaultMessage:
                "From Google, two to three days behind. Google can only filter by page and country.",
              description:
                "Note below the table of search terms, when some of the chosen filters do not apply to them.",
            })
          : t({
              id: "searchTerms.source",
              defaultMessage: "From Google, two to three days behind.",
              description: "Note below the table of search terms.",
            })}
      </p>
    </>
  )
}

// Under a term, the pages Google listed for it. Each leads to its own dashboard.
function Pages({
  id,
  label,
  url,
  view,
}: {
  id: string
  label: string
  url: string
  view: View
}) {
  const { answer, retry } = useAnswer<Page[]>(url)
  return (
    <div id={id} className="ms-2 border-s-2 border-chart-1/30 ps-2">
      <AnswerPanel
        answer={answer}
        retry={retry}
        loading={t({
          id: "searchTerms.loading",
          defaultMessage: "Asking Google…",
          description:
            "Shown while the panel of search terms waits for Google Search Console.",
        })}
        className="px-2 py-2"
      >
        {(pages) =>
          pages.length ? (
            <ul aria-label={label} className="grid">
              {pages.slice(0, 8).map((p) => {
                const text = (
                  <>
                    <span className="block truncate">{p.title || p.page}</span>
                    <span className="block text-xs text-muted-foreground tabular-nums">
                      {t(
                        {
                          id: "searchTerms.pageNumbers",
                          defaultMessage:
                            "{clicks, plural, one {# click} other {# clicks}}, shown {times, plural, one {# time} other {# times}}, position {position}",
                          description:
                            "Line below a page that Google listed for a search term: how often it was clicked, how often Google showed it, and its average position in the results, such as 3.2.",
                        },
                        {
                          clicks: p.clicks,
                          times: p.impressions,
                          position: place.format(p.position),
                        }
                      )}
                    </span>
                  </>
                )
                return (
                  <li key={p.page} className="min-w-0 text-sm">
                    {p.own ? (
                      <button
                        type="button"
                        title={t({
                          id: "common.onlyThisPage",
                          defaultMessage: "Show only this page",
                          description:
                            "Link or button that filters the dashboard to one page.",
                        })}
                        onClick={() => view.setFilter("page", p.page)}
                        className="w-full rounded-md px-2 py-1.5 text-start outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset"
                      >
                        {text}
                      </button>
                    ) : (
                      <div className="px-2 py-1.5">{text}</div>
                    )}
                  </li>
                )
              })}
            </ul>
          ) : (
            <p className="px-2 py-2 text-sm text-muted-foreground">
              {t({
                id: "searchTerms.noPages",
                defaultMessage: "Google does not say which pages.",
                description:
                  "Shown under a search term when Google names no page for it, which happens with rare searches.",
              })}
            </p>
          )
        }
      </AnswerPanel>
    </div>
  )
}
