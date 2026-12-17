import { useReducer } from "react"
import { CheckIcon, ChevronDownIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"
import { t } from "@/lib/i18n"
import { parseDay, presets, ymd } from "@/lib/stats"
import type { View } from "@/lib/view"
import { nextDateRange, rangeWith } from "@/machines/date-range"

export function PeriodPicker({ view }: { view: View }) {
  const { period } = view
  const [range, dispatch] = useReducer(nextDateRange, { state: "closed" })
  const preset = period.kind === "preset" ? period.key : undefined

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
          <Button
            variant="ghost"
            aria-label={t(
              {
                id: "periodPicker.label",
                defaultMessage: "Period: {period}",
                description:
                  "For screen readers, on the button in the top bar that opens the choice of period. period is the current one, such as “Last 30 days” or “3–9 March”.",
              },
              { period: period.label }
            )}
          />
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
              key={p.key}
              variant="ghost"
              className="justify-between font-normal"
              aria-pressed={preset === p.key}
              onClick={() => {
                view.setPreset(p.key)
                dispatch({ type: "close" })
              }}
            >
              {p.label}
              {preset === p.key && <CheckIcon />}
            </Button>
          ))}
        </div>
        <div>
          <Calendar
            mode="range"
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
              ? t({
                  id: "periodPicker.pickLast",
                  defaultMessage: "Now choose the last day",
                  description:
                    "Hint under the calendar after the first day of a period was chosen.",
                })
              : t({
                  id: "periodPicker.pickFirst",
                  defaultMessage: "Or choose the first day",
                  description:
                    "Hint under the calendar, beside a list of periods such as “Last 7 days”: instead of one of them, a person can choose days in the calendar.",
                })}
          </p>
        </div>
      </PopoverContent>
    </Popover>
  )
}
