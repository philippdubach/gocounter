import { useState } from "react"
import { shade } from "@/components/hours"
import world from "@/assets/world.json"
import { count, display, type Row } from "@/lib/stats"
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
        No countries known. Start the server with -geoip to see them.
      </p>
    )
  }
  return (
    <div onPointerLeave={() => setAt(undefined)}>
      <p role="status" className="mb-3 text-sm text-muted-foreground">
        {display("country", shown)},{" "}
        <span className="text-foreground tabular-nums">
          {count(visitors.get(shown) ?? 0)} visitors
        </span>
      </p>
      <svg
        viewBox={`0 0 ${world.width} ${world.height}`}
        role="img"
        aria-label="World map of visitors. The Countries tab has the same as a list."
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
