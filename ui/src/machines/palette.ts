// A box to search in: the palette that filters the dashboard, chooses a period and
// switches sites, and the one that adds a page to the first days.
//
//   closed ──open──▶ open (search "")
//   open ──type──▶ open (search)
//   open ──close──▶ closed
//
// Opening always starts with an empty search. Typing while closed changes nothing.

export type PaletteState =
  { state: "closed" } | { state: "open"; search: string }

export type PaletteEvent =
  { type: "open" } | { type: "close" } | { type: "type"; search: string }

export function nextPalette(
  now: PaletteState,
  event: PaletteEvent
): PaletteState {
  switch (event.type) {
    case "open":
      return { state: "open", search: "" }
    case "close":
      return now.state === "closed" ? now : { state: "closed" }
    case "type":
      return now.state === "open"
        ? { state: "open", search: event.search }
        : now
  }
}
