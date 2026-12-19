// One row open at a time in a list: a page with its sources, a source with its
// pages, or a search term with its pages.
//
//   closed ──toggle row──▶ open row
//   open row ──toggle the same row──▶ closed
//   open row ──toggle another row──▶ open another row
//   open row ──close──▶ closed
//
// A list answers whether one row is open, so the component never holds two
// contradictory values.

export type OpenRow =
  | { state: "closed" }
  | { state: "open"; id: string }

export type OpenRowEvent = { type: "toggle"; id: string } | { type: "close" }

export function nextOpenRow(now: OpenRow, event: OpenRowEvent): OpenRow {
  switch (event.type) {
    case "toggle":
      return now.state === "open" && now.id === event.id
        ? { state: "closed" }
        : { state: "open", id: event.id }
    case "close":
      return now.state === "closed" ? now : { state: "closed" }
  }
}

export const rowIsOpen = (now: OpenRow, id: string) =>
  now.state === "open" && now.id === id
