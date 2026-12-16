import { useState } from "react"
import { locale } from "@/lib/stats"

// 5 January 2026 was a Monday.
const day = (n: number, weekday: "short" | "long") =>
  new Date(2026, 0, 5 + n).toLocaleDateString(locale, { weekday })
const clock = (hour: number) => `${String(hour).padStart(2, "0")}:00`
const views = (n: number) =>
  `${n >= 10 ? Math.round(n) : Math.round(n * 10) / 10} views on average`

// The hours of the week, darker the more pages were read.
export function Hours({ hours }: { hours: number[][] | null }) {
  const [at, setAt] = useState<[number, number]>()
  if (!hours) {
    return (
      <p className="py-6 text-sm text-muted-foreground">
        Choose at least a week to see when people read.
      </p>
    )
  }
  const max = Math.max(...hours.flat())
  const busiest = hours.map((h) => h.indexOf(Math.max(...h)))
  const d = hours.findIndex((h, i) => h[busiest[i]] === max)
  const [showDay, showHour] = at ?? [d, busiest[d]]
  return (
    <div onPointerLeave={() => setAt(undefined)}>
      <p role="status" className="mb-3 text-sm text-muted-foreground">
        {at ? "" : "Busiest: "}
        {day(showDay, "long")} at {clock(showHour)},{" "}
        <span className="text-foreground tabular-nums">
          {views(hours[showDay][showHour])}
        </span>
      </p>
      <table className="w-full table-fixed border-separate border-spacing-0.5 text-xs text-muted-foreground">
        <caption className="sr-only">
          Average views per hour of the week, in your time zone
        </caption>
        <colgroup>
          <col className="w-9" />
          <col span={24} />
        </colgroup>
        <thead className="sr-only">
          <tr>
            <th>Day</th>
            {hours[0].map((_, h) => (
              <th key={h}>{clock(h)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {hours.map((row, d) => (
            <tr key={d}>
              <th scope="row" className="w-9 text-left font-normal">
                {day(d, "short")}
              </th>
              {row.map((n, h) => (
                <td
                  key={h}
                  onPointerEnter={() => setAt([d, h])}
                  className="h-7 rounded-[3px] p-0 hover:ring-2 hover:ring-foreground/50"
                  style={{ background: shade(n / max) }}
                >
                  <span className="sr-only">{views(n)}</span>
                </td>
              ))}
            </tr>
          ))}
        </tbody>
        <tfoot aria-hidden>
          <tr>
            <td />
            {[0, 6, 12, 18].map((h) => (
              <td key={h} colSpan={6} className="pt-1">
                {clock(h)}
              </td>
            ))}
          </tr>
        </tfoot>
      </table>
    </div>
  )
}

// One colour, from the empty grey to full, for a share from 0 to 1.
export const shade = (share: number) =>
  share > 0
    ? `color-mix(in oklab, var(--chart-1) ${Math.round(8 + 92 * share)}%, var(--background))`
    : "var(--muted)"
