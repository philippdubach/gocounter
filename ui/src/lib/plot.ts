// Where things go in a chart. Without React and without the page, so that the
// tests can ask it.

export type Value = number | null // Null is a point without a measurement.

// The numbers on the vertical axis: from 0, in even steps, up to max or just
// above it.
export function roundTicks(max: number, count: number, whole: boolean) {
  const rough = max / (count - 1)
  if (!(rough > 0)) return Array.from({ length: count }, (_, i) => i)
  const digits = Math.floor(Math.log10(rough)) + 1
  const grain = 10 ** digits * (digits === 1 ? 0.1 : 0.05)
  // Without the small part, 0.15 / 0.05 would be a little over 3.
  let step = Math.ceil(rough / grain - 1e-9) * grain
  if (whole) step = Math.ceil(step - 1e-9)
  return Array.from({ length: count }, (_, i) => tidy(i * step))
}

// Without what adding fractions leaves, as in 0.30000000000000004.
const tidy = (n: number) => Number(n.toPrecision(12))

export type Label = { index: number; x: number }

// Every nth label, with the smallest n that leaves gap between them. The first
// one moves inwards if it would begin before the chart does.
export function labelsThatFit(
  xs: number[],
  widthOf: (index: number) => number,
  end: number,
  gap: number
): Label[] {
  for (let step = 1; step <= xs.length; step++) {
    const labels: Label[] = []
    let from = 0
    for (let i = 0; i < xs.length; i += step) {
      const half = widthOf(i) / 2
      const x = i === 0 ? Math.max(xs[0], half) : xs[i]
      if (i > 0 && (x - half < from || x + half > end)) break
      labels.push({ index: i, x })
      from = x + half + gap
    }
    if (labels.length === Math.ceil(xs.length / step)) return labels
  }
  return []
}

// The runs of points that have a value, as a line breaks where one has none.
function runs(values: Value[]) {
  const all: number[][] = []
  values.forEach((v, i) => {
    if (v === null) return
    if (i > 0 && values[i - 1] !== null) all.at(-1)!.push(i)
    else all.push([i])
  })
  return all
}

type At = (value: number) => number

export const linePath = (xs: number[], values: Value[], y: At) =>
  runs(values)
    .map((run) => "M" + run.map((i) => `${xs[i]},${y(values[i]!)}`).join("L"))
    .join("")

export const areaPath = (xs: number[], values: Value[], y: At) =>
  runs(values)
    .map(
      (run) =>
        `M${xs[run[0]]},${y(0)}L` +
        run.map((i) => `${xs[i]},${y(values[i]!)}`).join("L") +
        `L${xs[run.at(-1)!]},${y(0)}Z`
    )
    .join("")

const widest = 48

// The bars of the points that pick chooses, as one shape: a year of them is one
// element, and joined ones have no seams between them.
export function barsPath(
  xs: number[],
  values: Value[],
  y: At,
  slot: number, // What each point has of the width.
  gaps: boolean, // Between bars, which then have round tops.
  radius: number,
  pick: (index: number) => boolean = () => true
) {
  const width = Math.min(gaps ? slot * 0.8 : slot, widest)
  let path = ""
  let open = false
  const base = y(0)
  values.forEach((v, i) => {
    if (!v || !pick(i)) {
      open = false
      return
    }
    const left = xs[i] - width / 2
    // A single visitor stays visible next to thousands.
    const top = Math.min(y(v), base - 2)
    if (gaps) {
      const r = Math.min(radius, width / 2, base - top)
      path += `M${left},${base}V${top + r}q0,${-r} ${r},${-r}h${width - 2 * r}q${r},0 ${r},${r}V${base}Z`
      return
    }
    if (open && width === slot) path = path.slice(0, path.lastIndexOf("V"))
    else path += `M${left},${base}`
    path += `V${top}H${left + width}V${base}`
    open = true
  })
  return path
}

export const nearest = (xs: number[], x: number) =>
  xs.reduce(
    (best, at, i) => (Math.abs(at - x) < Math.abs(xs[best] - x) ? i : best),
    0
  )

// Where a tooltip begins on one axis: after the point, or before it if it would
// leave the plot, and never outside.
export function besidePoint(
  at: number,
  size: number,
  start: number,
  length: number
) {
  const away = 10
  const after = at + away
  const place = after + size > start + length ? at - size - away : after
  return size <= length
    ? Math.max(Math.min(place, start + length - size), start)
    : Math.max(place, start)
}
