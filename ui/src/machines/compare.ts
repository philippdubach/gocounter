// The first days chart: compare the newest pages, or pages the owner chose.
//
//   newest ──place (add or remove)──▶ chosen
//   chosen ──place (add or remove)──▶ chosen
//   either ──span──▶ either (the chosen number of days changes)
//
// The five slots keep their colours: placing a page in a free slot or emptying
// one leaves the others where they are. `newest` takes the pages from the last
// answer; the first change freezes those slots into `chosen`.

export const compareSpans = [7, 30, 90] as const
export type CompareSpan = (typeof compareSpans)[number]
export const maxPlaces = 5

export type Place = string | null
export type Places = Place[]

export type Compare =
  | { state: "newest"; span: CompareSpan }
  | { state: "chosen"; span: CompareSpan; places: Places }

export type CompareEvent =
  | { type: "span"; days: CompareSpan }
  | { type: "place"; index: number; path: string | null; newest: Places }

export function nextCompare(now: Compare, event: CompareEvent): Compare {
  switch (event.type) {
    case "span":
      return now.span === event.days ? now : { ...now, span: event.days }
    case "place": {
      if (event.index < 0 || event.index >= maxPlaces) return now
      const base = now.state === "chosen" ? now.places : event.newest
      const places = Array.from({ length: maxPlaces }, (_, i) =>
        i === event.index ? event.path : (base[i] ?? null)
      )
      return { state: "chosen", span: now.span, places }
    }
  }
}

export const placesOf = (now: Compare, newest: Places): Places =>
  now.state === "chosen" ? now.places : newest
