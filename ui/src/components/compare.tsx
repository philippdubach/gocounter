import { useState } from "react"
import { PlusIcon, XIcon } from "lucide-react"
import { CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts"
import { AnswerPanel } from "@/components/answer-panel"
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
import { compact, count, dayMonth, type Stats } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import type { View } from "@/lib/view"

type Run = {
  path: string
  title: string
  first: string
  older: boolean
  days: number[]
}

const spans = [7, 30, 90]
// Five places, each with its colour. A page keeps its place, so removing one
// does not repaint the others.
type Places = (string | null)[]
const colors = [1, 2, 3, 4, 5].map((n) => `var(--chart-${n})`)

// The first days of several pages on one chart, each from its own first day.
export function Compare({ stats, view }: { stats: Stats; view: View }) {
  const [span, setSpan] = useState(30)
  // Undefined until someone chooses: then the server takes the newest pages.
  const [chosen, setChosen] = useState<Places>()
  const q = new URLSearchParams({ site: view.site, days: String(span) })
  for (const path of chosen ?? []) if (path) q.append("page", path)
  const { answer, retry } = useAnswer<Run[]>("/api/compare?" + q)
  return (
    <AnswerPanel
      answer={answer}
      retry={retry}
      loading="Loading…"
      className="grid h-80 place-items-center"
    >
      {(runs) => (
        <Runs {...{ runs, stats, span, setSpan, chosen, setChosen }} />
      )}
    </AnswerPanel>
  )
}

// While switching, runs still answers the last question: a page just added has
// no line yet, and one just removed is gone already.
function Runs({
  runs,
  stats,
  span,
  setSpan,
  chosen,
  setChosen,
}: {
  runs: Run[]
  stats: Stats
  span: number
  setSpan: (days: number) => void
  chosen?: Places
  setChosen: (places: Places) => void
}) {
  const places: Places = chosen ?? colors.map((_, i) => runs[i]?.path ?? null)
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
    setChosen(places.map((p, j) => (j === i ? path : p)))

  return (
    <div className="grid gap-4">
      <p className="text-sm text-pretty text-muted-foreground">
        Visitors each page gathered since its first day
        {chosen ? "." : ", for the newest pages with at least ten views."}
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
            title={`Visitors in the first ${span} days`}
          >
            <CartesianGrid vertical={false} />
            <XAxis
              dataKey="day"
              tick={{ fill: "var(--muted-foreground)" }}
              tickLine={false}
              axisLine={false}
              tickMargin={10}
              minTickGap={40}
              tickFormatter={(d: number) => `Day ${d}`}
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
                  labelFormatter={(_, p) => `Day ${p[0]?.payload.day}`}
                  formatter={(v, name) => {
                    const l = lines.find((l) => l.key === name)
                    return (
                      <span className="flex w-full min-w-0 items-center gap-2">
                        <Swatch color={l?.color} />
                        <span className="min-w-0 truncate text-muted-foreground">
                          {l?.title || l?.path}
                        </span>
                        <span className="ml-auto font-semibold text-foreground tabular-nums">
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
                ? "older than these statistics"
                : `since ${dayMonth(new Date(l.first))}`}
            </span>
            <span className="ml-auto shrink-0 tabular-nums">
              {count(l.days.at(-1) ?? 0)}
              <span className="text-muted-foreground">
                {" "}
                after {l.days.length} {l.days.length === 1 ? "day" : "days"}
              </span>
            </span>
            <Button
              variant="ghost"
              size="icon-sm"
              className="text-muted-foreground"
              aria-label={`Remove ${l.title || l.path}`}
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
          No page is new enough yet. Add the ones you want to compare.
        </p>
      )}
      <div className="flex flex-wrap items-center gap-1">
        <AddPage
          stats={stats}
          taken={places}
          disabled={free < 0}
          onAdd={(path) => place(free, path)}
        />
        <div role="group" aria-label="Days to compare" className="ml-auto flex">
          {spans.map((s) => (
            <Button
              key={s}
              variant="ghost"
              size="sm"
              className="font-normal text-muted-foreground aria-pressed:bg-muted aria-pressed:text-foreground"
              aria-pressed={s === span}
              onClick={() => setSpan(s)}
            >
              {s} days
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
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            variant="ghost"
            size="sm"
            className="-ml-2 text-muted-foreground"
            disabled={disabled}
          />
        }
      >
        <PlusIcon />
        {disabled ? "Remove one to add another" : "Add page"}
      </PopoverTrigger>
      <PopoverContent align="start" className="w-96 max-w-[90vw] p-0">
        <Command>
          <CommandInput placeholder="Find a page…" />
          <CommandList className="max-h-64">
            <CommandEmpty>No page in this period has that name.</CommandEmpty>
            {stats.breakdowns.page
              .filter((r) => !taken.includes(r.value))
              .map((r) => (
                <CommandItem
                  key={r.value}
                  value={r.value}
                  keywords={[r.title ?? ""]}
                  onSelect={() => {
                    setOpen(false)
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
              ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  )
}
