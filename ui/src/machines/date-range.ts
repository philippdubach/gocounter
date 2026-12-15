// The period menu. Two clicks on its calendar make a range.
//
//   closed ──open──▶ pickingFirst ──pick──▶ pickingLast ──pick──▶ closed
//
// Closing at any point forgets the first day.

export type DateRange =
  | { state: "closed" }
  | { state: "pickingFirst" }
  | { state: "pickingLast"; first: Date }

export type DateRangeEvent =
  { type: "open" } | { type: "close" } | { type: "pick"; day: Date }

export function nextDateRange(
  now: DateRange,
  event: DateRangeEvent
): DateRange {
  switch (event.type) {
    case "open":
      return now.state === "closed" ? { state: "pickingFirst" } : now
    case "close":
      return { state: "closed" }
    case "pick":
      return now.state === "pickingFirst"
        ? { state: "pickingLast", first: event.day }
        : { state: "closed" }
  }
}

// The range a click on this day completes, if it does.
export function rangeWith(now: DateRange, day: Date): [Date, Date] | undefined {
  if (now.state !== "pickingLast") return
  return now.first <= day ? [now.first, day] : [day, now.first]
}
