import { use, useReducer, useRef, type ReactNode } from "react"
import { PlusIcon, XIcon } from "lucide-react"
import { CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts"
import { AnswerPanel } from "@/components/answer-panel"
import { ChosenInView } from "@/components/chosen-in-view"
import { Button } from "@/components/ui/button"
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
} from "@/components/ui/chart"
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { t } from "@/lib/i18n"
import { Look } from "@/lib/look"
import { ranked } from "@/lib/search"
import { compact, count, dayMonth, pagesBy, type Stats } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import type { View } from "@/lib/view"
import {
  compareSpans,
  maxPlaces,
  nextCompare,
  placesOf,
  type CompareEvent,
  type Compare as CompareState,
  type Places,
} from "@/machines/compare"
import { nextPalette } from "@/machines/palette"

type Run = {
  path: string
  title: string
  first: string
  older: boolean
  days: number[]
}

// Five places, each with its colour. A page keeps its place, so removing one
// does not repaint the others.
const colors = Array.from(
  { length: maxPlaces },
  (_, i) => `var(--chart-${i + 1})`
)

// The first days of several pages on one chart, each from its own first day.
export function Compare({ stats, view }: { stats: Stats; view: View }) {
  const [compare, dispatch] = useReducer(nextCompare, {
    state: "newest",
    span: 30,
  })
  const q = new URLSearchParams({ site: view.site, days: String(compare.span) })
  if (compare.state === "chosen")
    for (const path of compare.places) if (path) q.append("page", path)
  const { answer, retry } = useAnswer<Run[]>("/api/compare?" + q)
  return (
    <AnswerPanel
      answer={answer}
      retry={retry}
      loading={t({
        id: "compare.loading",
        defaultMessage: "Loading…",
        description:
          "Shown while the chart that compares the first days of pages loads.",
      })}
      className="grid h-80 place-items-center"
    >
      {(runs) => (
        <Runs runs={runs} stats={stats} compare={compare} dispatch={dispatch} />
      )}
    </AnswerPanel>
  )
}

// While switching, runs still answers the last question: a page just added has
// no line yet, and one just removed is gone already.
function Runs({
  runs,
  stats,
  compare,
  dispatch,
}: {
  runs: Run[]
  stats: Stats
  compare: CompareState
  dispatch: (event: CompareEvent) => void
}) {
  const span = compare.span
  const newest: Places = colors.map((_, i) => runs[i]?.path ?? null)
  const places = placesOf(compare, newest)
  const lines = places.flatMap((path, i) => {
    const run = runs.find((r) => r.path === path)
    return run ? [{ ...run, key: `p${i}`, color: colors[i] }] : []
  })
  const points = Array.from({ length: span }, (_, day) => ({
    day: day + 1,
    ...Object.fromEntries(lines.map((l) => [l.key, l.days[day]])),
  }))
  const free = places.indexOf(null)
  const place = (i: number, path: string | null) =>
    dispatch({ type: "place", index: i, path, newest })

  return (
    <div className="grid gap-4" data-state={compare.state}>
      <p className="text-sm text-pretty text-muted-foreground">
        {compare.state === "chosen"
          ? t({
              id: "compare.intro.chosen",
              defaultMessage:
                "Visitors each page gathered since its first day.",
              description:
                "Sentence above a chart that compares several pages, each counted from the first day it had visitors.",
            })
          : t({
              id: "compare.intro.newest",
              defaultMessage:
                "Visitors each page gathered since its first day, for the newest pages with at least ten views.",
              description:
                "Sentence above a chart that compares several pages, each counted from the first day it had visitors. Used before someone chooses the pages.",
            })}
      </p>
      {lines.length > 0 && (
        <ChartContainer
          config={Object.fromEntries(
            lines.map((l) => [l.key, { label: l.title || l.path }])
          )}
          className="aspect-auto h-64 w-full"
        >
          <LineChart
            data={points}
            margin={{ top: 8, right: 8, bottom: 0, left: 0 }}
            title={t(
              {
                id: "compare.title",
                defaultMessage:
                  "Visitors in the first {days, plural, one {# day} other {# days}}",
                description:
                  "Title of the chart that compares the first days of pages, for screen readers. days is 7, 30 or 90.",
              },
              { days: span }
            )}
          >
            <CartesianGrid vertical={false} />
            <XAxis
              dataKey="day"
              tick={{ fill: "var(--muted-foreground)" }}
              tickLine={false}
              axisLine={false}
              tickMargin={10}
              minTickGap={40}
              tickFormatter={(d: number) =>
                t(
                  {
                    id: "compare.day",
                    defaultMessage: "Day {day}",
                    description:
                      "Label on the horizontal axis and in the tooltip of the chart that compares the first days of pages. day is the number of the day since the page's first, such as 1 or 14.",
                  },
                  { day: d }
                )
              }
            />
            <YAxis
              width="auto"
              tick={{ fill: "var(--muted-foreground)" }}
              tickLine={false}
              axisLine={false}
              tickCount={4}
              allowDecimals={false}
              tickFormatter={(v: number) => compact(v)}
            />
            <ChartTooltip
              cursor={{ stroke: "var(--muted-foreground)", strokeWidth: 1 }}
              isAnimationActive={false}
              itemSorter={(i) => -Number(i.value)}
              content={
                <ChartTooltipContent
                  className="max-w-80 bg-popover"
                  labelFormatter={(_, p) =>
                    t(
                      {
                        id: "compare.day",
                        defaultMessage: "Day {day}",
                        description:
                          "Label on the horizontal axis and in the tooltip of the chart that compares the first days of pages. day is the number of the day since the page's first, such as 1 or 14.",
                      },
                      { day: p[0]?.payload.day }
                    )
                  }
                  formatter={(v, name) => {
                    const l = lines.find((l) => l.key === name)
                    return (
                      <span className="flex w-full min-w-0 items-center gap-2">
                        <Swatch color={l?.color} />
                        <span className="min-w-0 truncate text-muted-foreground">
                          {l?.title || l?.path}
                        </span>
                        <span className="ms-auto font-semibold text-foreground tabular-nums">
                          {count(Number(v))}
                        </span>
                      </span>
                    )
                  }}
                />
              }
            />
            {lines.map((l) => (
              <Line
                key={l.key}
                dataKey={l.key}
                type="linear"
                stroke={l.color}
                strokeWidth={2}
                strokeLinejoin="round"
                isAnimationActive={false}
                dot={l.days.length === 1 ? { r: 4, fill: l.color } : false}
                activeDot={{
                  r: 5,
                  strokeWidth: 2,
                  stroke: "var(--background)",
                }}
              />
            ))}
          </LineChart>
        </ChartContainer>
      )}
      <ul>
        {lines.map((l) => (
          <li key={l.key} className="flex h-9 items-center gap-2.5 text-sm">
            <Swatch color={l.color} />
            <span className="min-w-0 truncate">{l.title || l.path}</span>
            <span className="shrink-0 text-muted-foreground max-sm:hidden">
              {l.older
                ? t({
                    id: "compare.older",
                    defaultMessage: "older than these statistics",
                    description:
                      "Next to a page in the list below the chart that compares pages: its first day lies before the oldest data. Lower case if the language allows.",
                  })
                : t(
                    {
                      id: "compare.since",
                      defaultMessage: "since {day}",
                      description:
                        "Next to a page in the list below the chart that compares pages. day is its first day, such as “3 May”. Lower case if the language allows.",
                    },
                    { day: dayMonth(new Date(l.first)) }
                  )}
            </span>
            <span className="ms-auto shrink-0 tabular-nums">
              {t(
                {
                  id: "compare.after",
                  defaultMessage:
                    "{visitors} <muted>after {days, plural, one {# day} other {# days}}</muted>",
                  description:
                    "At the end of a page's row below the chart that compares pages. visitors is a number such as 1,204, days a number such as 30; the part in <muted> is grey.",
                },
                {
                  visitors: count(l.days.at(-1) ?? 0),
                  days: l.days.length,
                  muted: (chunks: ReactNode[]) => (
                    <span className="text-muted-foreground">{chunks}</span>
                  ),
                }
              )}
            </span>
            <Button
              variant="ghost"
              size="icon-sm"
              className="text-muted-foreground"
              aria-label={t(
                {
                  id: "compare.remove",
                  defaultMessage: "Remove {page}",
                  description:
                    "Button with an X icon that removes a page from the comparison, read by screen readers. page is a title or path such as /blog/.",
                },
                { page: l.title || l.path }
              )}
              disabled={lines.length === 1}
              onClick={() => place(places.indexOf(l.path), null)}
            >
              <XIcon />
            </Button>
          </li>
        ))}
      </ul>
      {lines.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {t({
            id: "compare.none",
            defaultMessage:
              "No page is new enough yet. Add the ones you want to compare.",
            description:
              "Shown instead of the chart that compares pages when no page is new enough.",
          })}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-1">
        <AddPage
          stats={stats}
          taken={places}
          disabled={free < 0}
          onAdd={(path) => place(free, path)}
        />
        <div
          role="group"
          aria-label={t({
            id: "compare.span",
            defaultMessage: "Days to compare",
            description:
              "Name of a group of buttons (7 days, 30 days, 90 days) below the chart that compares pages, read by screen readers.",
          })}
          className="ms-auto flex"
        >
          {compareSpans.map((s) => (
            <Button
              key={s}
              variant="ghost"
              size="sm"
              className="font-normal text-muted-foreground aria-pressed:bg-muted aria-pressed:text-foreground"
              aria-pressed={s === span}
              onClick={() => dispatch({ type: "span", days: s })}
            >
              {t(
                {
                  id: "compare.days",
                  defaultMessage: "{days, plural, one {# day} other {# days}}",
                  description:
                    "Button below the chart that compares pages, to compare the first days of each. days is 7, 30 or 90.",
                },
                { days: s }
              )}
            </Button>
          ))}
        </div>
      </div>
    </div>
  )
}

const Swatch = ({ color }: { color?: string }) => (
  <span
    aria-hidden
    className="size-2.5 shrink-0 rounded-[3px]"
    style={{ background: color }}
  />
)

function AddPage({
  stats,
  taken,
  disabled,
  onAdd,
}: {
  stats: Stats
  taken: Places
  disabled: boolean
  onAdd: (path: string) => void
}) {
  const [search, dispatch] = useReducer(nextPalette, { state: "closed" })
  const find = search.state === "open" ? search.search : ""
  const list = useRef<HTMLDivElement>(null)
  // In the order of the list of pages, then matched as lib/search.ts does.
  const { sort } = use(Look)
  const pages = pagesBy(
    stats.breakdowns.page,
    sort === "visitors" ? "visitors" : "views"
  ).filter((r) => !taken.includes(r.value))
  return (
    <Popover
      open={search.state === "open"}
      onOpenChange={(open) => dispatch({ type: open ? "open" : "close" })}
    >
      <PopoverTrigger
        render={
          <Button
            variant="ghost"
            size="sm"
            className="-ms-2 text-muted-foreground"
            disabled={disabled}
          />
        }
      >
        <PlusIcon />
        {disabled
          ? t({
              id: "compare.full",
              defaultMessage: "Remove one to add another",
              description:
                "Disabled button below the chart that compares pages, when it already has five pages.",
            })
          : t({
              id: "compare.add",
              defaultMessage: "Add page",
              description:
                "Button below the chart that compares pages; opens a search for a page to add.",
            })}
      </PopoverTrigger>
      <PopoverContent align="start" className="w-96 max-w-[90vw] p-0">
        <Command shouldFilter={false}>
          <CommandInput
            value={find}
            onValueChange={(search) => dispatch({ type: "type", search })}
            placeholder={t({
              id: "compare.find",
              defaultMessage: "Find a page…",
              description:
                "Placeholder of the search field for a page to add to the comparison.",
            })}
          />
          <ChosenInView list={list} search={find} />
          <CommandList ref={list} className="max-h-64">
            <CommandEmpty>
              {t({
                id: "compare.notFound",
                defaultMessage: "No page in this period has that name.",
                description:
                  "Shown when the search for a page to add to the comparison finds nothing.",
              })}
            </CommandEmpty>
            {ranked(find, pages, (r) => [r.title || r.value, r.value]).map(
              ({ item: r }) => (
                <CommandItem
                  key={r.value}
                  value={r.value}
                  onSelect={() => {
                    dispatch({ type: "close" })
                    onAdd(r.value)
                  }}
                >
                  <span className="truncate">{r.title || r.value}</span>
                  {r.title && (
                    <span className="min-w-0 truncate text-muted-foreground">
                      {r.value}
                    </span>
                  )}
                </CommandItem>
              )
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
