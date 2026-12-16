import { useState } from "react"
import { Button } from "@/components/ui/button"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { count, share } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import type { View } from "@/lib/view"

type Term = {
  term: string
  clicks: number
  impressions: number
  position: number
}
type Found = { connected: boolean; terms: Term[] }

const head = "h-8 px-2 text-right font-normal text-muted-foreground"
const cell = "w-px px-2 py-1.5 text-right tabular-nums"
const initial = 7

// What people typed into Google, from Search Console. Google can narrow it to a
// page or a country, not to the other filters.
export function SearchTerms({ view }: { view: View }) {
  const [all, setAll] = useState(false)
  const { site, period, filters } = view
  const q = new URLSearchParams({ site, from: period.from, to: period.to })
  for (const [key, value] of filters)
    if (key === "page" || key === "country") q.set(key, value)
  const ignored = filters.some(([k]) => k !== "page" && k !== "country")
  const answer = useAnswer<Found>("/api/search?" + q)

  const say = (text: string) => (
    <p
      role="status"
      data-state={answer.state}
      className="py-6 text-sm text-pretty text-muted-foreground"
    >
      {text}
    </p>
  )
  if (answer.state === "loading") return say("Asking Google…")
  if (answer.state === "failed") return say(answer.message)
  const { connected, terms } = answer.data
  if (!connected)
    return say(
      "Connect Google Search Console to see what people searched for. The README says how, under “Search terms”."
    )
  if (!terms.length)
    return say(
      "Google has no search terms for this. Its numbers are two to three days behind."
    )
  return (
    <>
      <Table>
        <TableHeader className="[&_tr]:border-0">
          <TableRow className="hover:bg-transparent">
            <TableHead className={head + " pl-2 text-left"}>
              <span className="sr-only">Term</span>
            </TableHead>
            <TableHead className={head}>Clicks</TableHead>
            <TableHead className={head} title="Of those who saw the result">
              Clicked
            </TableHead>
            <TableHead className={head} title="Average place in the results">
              Place
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {(all ? terms : terms.slice(0, initial)).map((t) => (
            <TableRow key={t.term} className="border-0 hover:bg-transparent">
              <TableCell className="max-w-0 truncate py-1.5" title={t.term}>
                {t.term}
              </TableCell>
              <TableCell className={cell}>{count(t.clicks)}</TableCell>
              <TableCell
                className={cell}
                title={`Shown ${count(t.impressions)} times`}
              >
                {share(t.clicks, t.impressions)}
              </TableCell>
              <TableCell className={cell}>{t.position.toFixed(1)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {terms.length > initial && (
        <Button
          variant="ghost"
          size="sm"
          className="mt-1 -ml-0.5 text-muted-foreground"
          aria-expanded={all}
          onClick={() => setAll(!all)}
        >
          {all ? "Show fewer" : `Show ${terms.length - initial} more`}
        </Button>
      )}
      <p className="mt-2 px-2 text-xs text-muted-foreground">
        From Google, two to three days behind.
        {ignored && " Google can only filter by page and country."}
      </p>
    </>
  )
}
