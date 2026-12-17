import { useState, type ReactNode } from "react"
import { shade } from "@/components/hours"
import world from "@/assets/world.json"
import { display, type Row } from "@/lib/stats"
import { t } from "@/lib/i18n"
import type { View } from "@/lib/view"

// Visitors by country. The list of countries next to it has the same numbers
// for those who cannot see or point at the map.
export default function WorldMap({ rows, view }: { rows: Row[]; view: View }) {
  const [at, setAt] = useState<string>()
  const visitors = new Map(rows.map((r) => [r.value, r.visitors]))
  const known = rows.filter((r) => r.value)
  const max = Math.max(1, ...known.map((r) => r.visitors))
  const shown = at ?? known[0]?.value
  const part = (code: string) => {
    const n = visitors.get(code) ?? 0
    return {
      // The root keeps small countries visible next to a large one.
      fill: shade(Math.sqrt(n / max)),
      className: n ? "cursor-pointer hover:stroke-foreground" : undefined,
      onPointerEnter: () => setAt(code || undefined),
      onClick: n ? () => view.setFilter("country", code) : undefined,
    }
  }
  if (!known.length) {
    return (
      <p className="py-6 text-sm text-muted-foreground">
        {t({
          id: "worldMap.noCountries",
          defaultMessage:
            "No countries known. Start the server with -geoip to see them.",
          description:
            "Shown instead of the world map when no visit has a country. -geoip is a command-line option; do not translate it.",
        })}
      </p>
    )
  }
  return (
    <div onPointerLeave={() => setAt(undefined)}>
      <p role="status" className="mb-3 text-sm text-muted-foreground">
        {t(
          {
            id: "worldMap.country",
            defaultMessage:
              "{country}, <number>{visitors, plural, one {# visitor} other {# visitors}}</number>",
            description:
              "Line above the world map for the country under the pointer, or the top country. country is a name such as “Germany”; the part in <number> stands out.",
          },
          {
            country: display("country", shown),
            visitors: visitors.get(shown) ?? 0,
            number: (chunks: ReactNode[]) => (
              <span className="text-foreground tabular-nums">{chunks}</span>
            ),
          }
        )}
      </p>
      <svg
        viewBox={`0 0 ${world.width} ${world.height}`}
        role="img"
        aria-label={t({
          id: "worldMap.label",
          defaultMessage:
            "World map of visitors. The Countries tab lists the same numbers.",
          description:
            "Read by screen readers for the world map. “Countries” is the name of a tab next to the map.",
        })}
        className="w-full stroke-background"
        strokeWidth={0.5}
      >
        {(world.shapes as [string, string][]).map(([code, d], i) => (
          <path key={i} d={d} {...part(code)} />
        ))}
        {(world.dots as [string, number, number][])
          .filter(([code]) => visitors.get(code))
          .map(([code, x, y]) => (
            <circle key={code} cx={x} cy={y} r={4} {...part(code)} />
          ))}
      </svg>
    </div>
  )
}
