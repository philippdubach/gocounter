import { useState, type ReactNode } from "react"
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
type Found = { connected: boolean; terms: Term[] }

const head = "h-8 px-2 text-end font-normal text-muted-foreground"
const cell = "w-px px-2 py-1.5 text-end tabular-nums"
const initial = 7
const place = new Intl.NumberFormat(locale, {
  minimumFractionDigits: 1,
  maximumFractionDigits: 1,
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
  openSettings,
}: {
  found: Found
  ignored: boolean
  openSettings: () => void
}) {
  const [all, setAll] = useState(false)
  const content = contentOf(found)
  if (content !== "terms")
    return (
      <p
        data-state={content}
        className="py-6 text-sm text-pretty text-muted-foreground"
      >
        {says(content, openSettings)}
      </p>
    )
  const { terms } = found
  return (
    <>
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
          {(all ? terms : terms.slice(0, initial)).map((term) => (
            <TableRow key={term.term} className="border-0 hover:bg-transparent">
              <TableCell className="max-w-0 truncate py-1.5" title={term.term}>
                {term.term}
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
          ))}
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
