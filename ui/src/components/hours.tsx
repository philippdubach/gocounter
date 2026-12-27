import { useState, type ReactNode } from "react"
import { t } from "@/lib/i18n"
import { locale } from "@/lib/stats"

// Made once, because a formatter takes far longer to make than to use. These
// names are the same in every time zone, so UTC does for all.
const formatter = (options: Intl.DateTimeFormatOptions) =>
  new Intl.DateTimeFormat(locale, { ...options, timeZone: "UTC" })
const days = {
  short: formatter({ weekday: "short" }),
  long: formatter({ weekday: "long" }),
}
const time = formatter({ hour: "2-digit", minute: "2-digit" })

// 5 January 2026 was a Monday.
const day = (n: number, weekday: "short" | "long") =>
  days[weekday].format(Date.UTC(2026, 0, 5 + n))
const clock = (hour: number) => time.format(Date.UTC(2026, 0, 5, hour))
const views = (n: number) =>
  t(
    {
      id: "hours.views",
      defaultMessage:
        "{views, plural, one {# view on average} other {# views on average}}",
      description:
        "Average page views in one hour of the week, such as “4.5 views on average”. Shown in the line above the grid of hours and read by screen readers in each cell.",
    },
    { views: n >= 10 ? Math.round(n) : Math.round(n * 10) / 10 }
  )
const number = (chunks: ReactNode[]) => (
  <span className="text-foreground tabular-nums">{chunks}</span>
)

// The hours of the week, darker the more pages were read.
export function Hours({ hours }: { hours: number[][] | null }) {
  const [at, setAt] = useState<[number, number]>()
  if (!hours) {
    return (
      <p className="py-6 text-sm text-muted-foreground">
        {t({
          id: "hours.tooShort",
          defaultMessage: "Choose at least a week to see when people read.",
          description:
            "Shown instead of the grid of hours of the week when the chosen period is shorter than a week.",
        })}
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
        {at
          ? t(
              {
                id: "hours.at",
                defaultMessage: "{day} at {hour}, <number>{views}</number>",
                description:
                  "Line above the grid of hours of the week, for the hour under the pointer. day is a weekday such as “Monday”, hour a time such as “14:00”, views a text such as “4.5 views on average”.",
              },
              {
                day: day(showDay, "long"),
                hour: clock(showHour),
                views: views(hours[showDay][showHour]),
                number,
              }
            )
          : t(
              {
                id: "hours.busiest",
                defaultMessage:
                  "Busiest: {day} at {hour}, <number>{views}</number>",
                description:
                  "Line above the grid of hours of the week, for the hour with the most views. day is a weekday such as “Monday”, hour a time such as “14:00”, views a text such as “4.5 views on average”.",
              },
              {
                day: day(showDay, "long"),
                hour: clock(showHour),
                views: views(hours[showDay][showHour]),
                number,
              }
            )}
      </p>
      <table className="w-full table-fixed border-separate border-spacing-0.5 text-xs text-muted-foreground">
        <caption className="sr-only">
          {t({
            id: "hours.caption",
            defaultMessage:
              "Average views per hour of the week, in your time zone",
            description:
              "Caption of the grid of hours of the week, read by screen readers.",
          })}
        </caption>
        <colgroup>
          <col className="w-9" />
          <col span={24} />
        </colgroup>
        <thead className="sr-only">
          <tr>
            <th>
              {t({
                id: "hours.day",
                defaultMessage: "Day",
                description:
                  "Column head for the weekdays in the grid of hours of the week, read by screen readers.",
              })}
            </th>
            {hours[0].map((_, h) => (
              <th key={h}>{clock(h)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {hours.map((row, d) => (
            <tr key={d}>
              <th scope="row" className="w-9 text-start font-normal">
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
