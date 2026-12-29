// Settings that save as soon as they change, one request at a time, so that the
// last change is also the last to arrive.
//
//   saved ──change──▶ saving ──done──▶ saved
//   saving ──change──▶ saving    (waits behind the request on its way)
//   saving ──done────▶ saving    (sends what waited)
//   saving ──failed──▶ failed ──retry, or change──▶ saving
//
// A failure keeps what was not saved, and the next try sends it again. unsaved
// tells what the server does not have yet, which the page shows all the same.

export type Saving<T> =
  | { state: "saved" }
  | { state: "saving"; sending: Partial<T>; waiting: Partial<T> | null }
  | { state: "failed"; message: string; unsent: Partial<T> }

export type SavingEvent<T> =
  | { type: "change"; part: Partial<T> }
  | { type: "retry" }
  | { type: "done" }
  | { type: "failed"; message: string }

export function nextSaving<T>(
  now: Saving<T>,
  event: SavingEvent<T>
): Saving<T> {
  switch (event.type) {
    case "change":
      switch (now.state) {
        case "saved":
          return { state: "saving", sending: event.part, waiting: null }
        case "saving":
          return { ...now, waiting: { ...now.waiting, ...event.part } }
        case "failed":
          return {
            state: "saving",
            sending: { ...now.unsent, ...event.part },
            waiting: null,
          }
      }
      break
    case "retry":
      return now.state === "failed"
        ? { state: "saving", sending: now.unsent, waiting: null }
        : now
    case "done":
      if (now.state !== "saving") return now
      return now.waiting
        ? { state: "saving", sending: now.waiting, waiting: null }
        : { state: "saved" }
    case "failed":
      return now.state === "saving"
        ? {
            state: "failed",
            message: event.message,
            unsent: unsaved(now),
          }
        : now
  }
}

export function unsaved<T>(now: Saving<T>): Partial<T> {
  switch (now.state) {
    case "saved":
      return {}
    case "saving":
      return { ...now.sending, ...now.waiting }
    case "failed":
      return now.unsent
  }
}
