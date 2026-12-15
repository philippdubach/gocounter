import { useReducer } from "react"
import { CheckIcon, ChevronDownIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { parseDay, presets, ymd } from "@/lib/stats"
import type { View } from "@/lib/view"
import { nextDateRange, rangeWith } from "@/machines/date-range"

export function PeriodPicker({ view }: { view: View }) {
  const { period } = view
  const [range, dispatch] = useReducer(nextDateRange, { state: "closed" })
  const preset = period.kind === "preset" ? period.days : undefined

  function pick(day: Date) {
    const dates = rangeWith(range, day)
    if (dates) view.setDates(ymd(dates[0]), ymd(dates[1]))
    dispatch({ type: "pick", day })
  }

  return (
    <Popover
      open={range.state !== "closed"}
      onOpenChange={(open) => dispatch({ type: open ? "open" : "close" })}
    >
      <PopoverTrigger
        render={
          <Button variant="ghost" aria-label={`Period: ${period.label}`} />
        }
      >
        {period.label}
        <ChevronDownIcon className="text-muted-foreground" />
      </PopoverTrigger>
      <PopoverContent
        align="end"
        className="w-auto flex-col gap-1 p-1.5 sm:flex-row sm:gap-3"
      >
        <div className="grid content-start sm:w-40">
          {presets.map((p) => (
            <Button
              key={p.days}
              variant="ghost"
              className="justify-between font-normal"
              aria-pressed={preset === p.days}
              onClick={() => {
                view.setDays(p.days)
                dispatch({ type: "close" })
              }}
            >
              {p.label}
              {preset === p.days && <CheckIcon />}
            </Button>
          ))}
        </div>
        <div>
          <Calendar
            mode="range"
            weekStartsOn={1}
            defaultMonth={parseDay(period.to)}
            disabled={{ after: new Date() }}
            selected={
              range.state === "pickingLast"
                ? { from: range.first, to: range.first }
                : { from: parseDay(period.from), to: parseDay(period.to) }
            }
            onSelect={(_, day) => pick(day)}
          />
          <p className="px-2 pb-1 text-xs text-muted-foreground" role="status">
            {range.state === "pickingLast"
              ? "Now choose the last day"
              : "Or choose the first day"}
          </p>
        </div>
      </PopoverContent>
    </Popover>
  )
}
