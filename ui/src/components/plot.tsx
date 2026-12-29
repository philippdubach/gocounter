import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
  type TouchEvent,
} from "react"
import {
  areaPath,
  barsPath,
  besidePoint,
  labelsThatFit,
  linePath,
  nearest,
  roundTicks,
  type Value,
} from "@/lib/plot"
import { cn } from "@/lib/utils"

export type Series = { key: string; color: string; values: Value[] }

type XAxis =
  // Points evenly spread, with as many labels as fit.
  | { label: (index: number) => string }
  // Points and labels at fixed places, from 0 to 1.
  | { at: number[]; ticks: { at: number; label: string }[] }

type YAxis = {
  format: (value: number) => string
  whole?: boolean // No fractions between the numbers.
  ticks?: number[]
}

export type PlotProps = {
  title: string // For screen readers.
  className: string // With a height.
  form: "area" | "lines" | "joined" | "bars" // Joined bars have no gaps.
  series: Series[]
  x: XAxis
  y?: YAxis // Without it, the chart has no scale and no grid.
  small?: boolean
  marks?: number[] // Points with a dashed line.
  chosen?: number
  tip: (index: number) => ReactNode
  onChoose?: (index: number) => void
}

// The point under the pointer, or the one the arrow keys reached.
type Pointed = { index: number; y: number; by: "pointer" | "keys" }

// A chart that fills its box. The dashboard needs few kinds, and a library that
// draws them was a third of its script.
export function Plot(props: PlotProps) {
  const { title, className, form, series, x, y, small, chosen, tip } = props
  const { marks = [], onChoose } = props
  const [box, watchBox] = useBox()
  const textWidth = useTextWidth()
  const [pointed, setPointed] = useState<Pointed | null>(null)

  const length = series[0]?.values.length ?? 0
  const max = Math.max(
    0,
    ...series.map((s) =>
      s.values.reduce<number>((m, v) => Math.max(m, v ?? 0), 0)
    )
  )
  const ticks = y?.ticks ?? roundTicks(max, y ? 4 : 5, !y || !!y.whole)
  const font = `${small ? 11 : 12}px ${box?.family}`
  const isBars = form === "bars" || form === "joined"

  // The plot, inside its axes.
  const top = small ? 4 : 8
  const left = y
    ? Math.round(
        Math.max(...ticks.map((v) => textWidth(font, y.format(v)))) + 8
      )
    : 8
  // A label at the very end needs room for its second half.
  const lastLabel = "at" in x ? textWidth(font, x.ticks.at(-1)!.label) : 0
  const right = Math.max(8, Math.ceil(lastLabel / 2) + 1)
  const width = Math.max(0, (box?.width ?? 0) - left - right)
  const height = Math.max(0, (box?.height ?? 0) - top - 30)
  const bottom = top + height
  const slot = width / Math.max(1, length)
  const xs = Array.from({ length }, (_, i) =>
    "at" in x
      ? left + x.at[i] * width
      : isBars
        ? left + (i + 0.5) * slot
        : left + (length > 1 ? (i / (length - 1)) * width : width / 2)
  )
  const yOf = (v: number) => bottom - (v / ticks.at(-1)!) * height
  const labels =
    "at" in x
      ? x.ticks.map((t) => ({ x: left + t.at * width, text: t.label }))
      : labelsThatFit(
          xs,
          (i) => textWidth(font, x.label(i)),
          box?.width ?? 0,
          40
        ).map((l) => ({ x: l.x, text: x.label(l.index) }))

  // The numbers can become fewer while the pointer rests.
  const active = pointed && pointed.index < length ? pointed : null
  const indexAt = (px: number, py: number) =>
    px >= left && px <= left + width && py >= top && py <= bottom && length
      ? nearest(xs, px)
      : null
  function point(target: HTMLElement, clientX: number, clientY: number) {
    const at = target.getBoundingClientRect()
    const index = indexAt(clientX - at.left, clientY - at.top)
    setPointed(
      index === null ? null : { index, y: clientY - at.top, by: "pointer" }
    )
    return index
  }
  function click(e: MouseEvent<HTMLElement>) {
    const index = point(e.currentTarget, e.clientX, e.clientY)
    // A double click chooses the point once; a second time would undo it. On a
    // phone, two taps are two choices.
    if (e.detail > 1 && !matchMedia("(hover: none)").matches) return
    if (index !== null) onChoose?.(index)
  }
  function press(e: KeyboardEvent) {
    if (!length) return
    const last = length - 1
    const now = active?.index
    const to = {
      ArrowRight: now === undefined ? 0 : Math.min(now + 1, last),
      ArrowLeft: now === undefined ? last : Math.max(now - 1, 0),
      Home: 0,
      End: last,
    }[e.key]
    if (to !== undefined)
      setPointed({ index: to, y: top + height / 2, by: "keys" })
    else if (e.key === "Escape" && active) setPointed(null)
    else if (e.key === "Enter" && now !== undefined && onChoose) onChoose(now)
    else return
    e.preventDefault()
  }

  const line = small ? 1.5 : 2
  const dot = small ? 3 : 4
  const joined = form === "joined"
  const bars = (values: Value[], pick?: (i: number) => boolean) =>
    barsPath(xs, values, yOf, slot, !joined, small ? 2 : 3, pick)

  return (
    <div
      ref={watchBox}
      data-slot="plot"
      role="application"
      aria-label={title}
      tabIndex={0}
      className={cn(
        "relative rounded-sm text-xs outline-none select-none focus-visible:ring-3 focus-visible:ring-ring/50",
        onChoose && "cursor-pointer",
        className
      )}
      onMouseMove={(e) => point(e.currentTarget, e.clientX, e.clientY)}
      onTouchMove={(e: TouchEvent<HTMLElement>) =>
        point(e.currentTarget, e.touches[0].clientX, e.touches[0].clientY)
      }
      onMouseLeave={() => setPointed(null)}
      onClick={click}
      onKeyDown={press}
      onBlur={() => setPointed(null)}
    >
      {box && (
        <svg
          aria-hidden
          width={box.width}
          height={box.height}
          className="absolute inset-0"
        >
          {y &&
            ticks.map((v) => (
              <line
                key={v}
                x1={left}
                x2={left + width}
                y1={yOf(v)}
                y2={yOf(v)}
                className="stroke-border/50"
              />
            ))}
          {small && (
            <line
              x1={left}
              x2={left + width}
              y1={bottom}
              y2={bottom}
              className="stroke-border"
            />
          )}
          {active && isBars && (
            <rect
              x={xs[active.index] - slot / 2}
              y={top}
              width={slot}
              height={height}
              className="fill-muted"
            />
          )}
          {series.map((s) =>
            isBars ? (
              <g key={s.key} fill={s.color}>
                {chosen === undefined ? (
                  <path d={bars(s.values)} />
                ) : (
                  <>
                    <path
                      d={bars(s.values, (i) => i !== chosen)}
                      fillOpacity={0.3}
                    />
                    <path d={bars(s.values, (i) => i === chosen)} />
                  </>
                )}
              </g>
            ) : (
              <g key={s.key} fill={s.color}>
                {form === "area" && (
                  <path d={areaPath(xs, s.values, yOf)} fillOpacity={0.08} />
                )}
                <path
                  d={linePath(xs, s.values, yOf)}
                  fill="none"
                  stroke={s.color}
                  strokeWidth={line}
                  strokeLinejoin="round"
                />
                {/* A line needs two points. */}
                {s.values.filter((v) => v !== null).length === 1 &&
                  s.values.map(
                    (v, i) =>
                      v !== null && (
                        <circle key={i} cx={xs[i]} cy={yOf(v)} r={dot} />
                      )
                  )}
              </g>
            )
          )}
          {marks.map((i) => (
            <line
              key={i}
              x1={xs[i]}
              x2={xs[i]}
              y1={top}
              y2={bottom}
              strokeDasharray="3 3"
              className="stroke-muted-foreground"
            />
          ))}
          {/* Many bars are too thin to tell the chosen one by its colour. */}
          {chosen !== undefined && (!isBars || length > 60) && (
            <line
              x1={xs[chosen]}
              x2={xs[chosen]}
              y1={top}
              y2={bottom}
              strokeWidth={2}
              className="stroke-foreground"
            />
          )}
          <g className="fill-muted-foreground" fontSize={small ? 11 : 12}>
            {labels.map((l) => (
              <text
                key={l.x}
                x={l.x}
                y={bottom + (small ? 12 : 16)}
                dy="0.71em"
                textAnchor="middle"
              >
                {l.text}
              </text>
            ))}
            {y &&
              ticks.map((v) => (
                <text
                  key={v}
                  x={left - 8}
                  y={yOf(v)}
                  dy="0.355em"
                  textAnchor="end"
                >
                  {y.format(v)}
                </text>
              ))}
          </g>
          {active && !isBars && (
            <>
              <line
                x1={xs[active.index]}
                x2={xs[active.index]}
                y1={top}
                y2={bottom}
                className="stroke-border"
              />
              {series.map((s) => {
                const v = s.values[active.index]
                return (
                  v != null && (
                    <circle
                      key={s.key}
                      cx={xs[active.index]}
                      cy={yOf(v)}
                      r={small ? 4 : 5}
                      fill={s.color}
                      strokeWidth={2}
                      className="stroke-background"
                    />
                  )
                )
              })}
            </>
          )}
        </svg>
      )}
      <Tip
        live={active?.by === "keys"}
        at={
          active &&
          series.some((s) => s.values[active.index] != null) && {
            x: xs[active.index],
            y: active.y,
          }
        }
        plot={{ left, top, width, height }}
      >
        {active && tip(active.index)}
      </Tip>
    </div>
  )
}

// The box around the numbers of a point. It stays in the page while empty, so
// that screen readers read what the arrow keys put into it.
function Tip({
  live,
  at,
  plot,
  children,
}: {
  live: boolean
  at: { x: number; y: number } | null | false
  plot: { left: number; top: number; width: number; height: number }
  children: ReactNode
}) {
  const ref = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el || !at) return
    const px = besidePoint(at.x, el.offsetWidth, plot.left, plot.width)
    const py = besidePoint(at.y, el.offsetHeight, plot.top, plot.height)
    el.style.transform = `translate(${px}px, ${py}px)`
  })
  return (
    <div
      ref={ref}
      aria-live={live ? "polite" : "off"}
      className="pointer-events-none absolute top-0 z-10 w-max"
      style={{ left: 0 }} // Not the side where reading starts: x counts from the left.
    >
      {at && (
        <div className="grid min-w-32 items-start gap-1.5 rounded-lg border border-border/50 bg-popover px-2.5 py-1.5 text-xs shadow-xl">
          {children}
        </div>
      )}
    </div>
  )
}

type Box = { width: number; height: number; family: string }

// The size of an element, known before the first paint. React calls the
// function that a ref returns when the element leaves.
function useBox() {
  const [box, setBox] = useState<Box | null>(null)
  const watch = useCallback((el: HTMLElement | null) => {
    if (!el) return
    const measure = () =>
      setBox((old) => {
        const now = {
          width: el.clientWidth,
          height: el.clientHeight,
          family: getComputedStyle(el).fontFamily,
        }
        return old?.width === now.width &&
          old.height === now.height &&
          old.family === now.family
          ? old
          : now
      })
    measure()
    const seen = new ResizeObserver(measure)
    seen.observe(el)
    return () => seen.disconnect()
  }, [])
  return [box, watch] as const
}

const canvas = document.createElement("canvas").getContext("2d")
const known = new Map<string, number>()

// How wide a text is, without putting it into the page. A font that arrives
// later changes that.
function useTextWidth() {
  const [, again] = useState(0)
  useEffect(() => {
    const arrived = () => {
      known.clear()
      again((n) => n + 1)
    }
    document.fonts.addEventListener("loadingdone", arrived)
    return () => document.fonts.removeEventListener("loadingdone", arrived)
  }, [])
  return (font: string, text: string) => {
    const key = font + text
    let width = known.get(key)
    if (width === undefined) {
      if (canvas) canvas.font = font
      width = canvas?.measureText(text).width ?? text.length * 7
      known.set(key, width)
    }
    return width
  }
}
