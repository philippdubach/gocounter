// Addresses left out of the counts, while the list is saved.
//
//   none ──send──▶ sending ──saved──▶ none
//                    sending ──failed──▶ failed ──send──▶ sending
//
// A click while sending changes nothing; the buttons are disabled then too.
// A failure keeps the sentence it gave, and the next send replaces it.

export type IgnoreChange =
  | { state: "none" }
  | { state: "sending" }
  | { state: "failed"; message: string }

export type IgnoreChangeEvent =
  { type: "send" } | { type: "saved" } | { type: "failed"; message: string }

export function nextIgnoreChange(
  now: IgnoreChange,
  event: IgnoreChangeEvent
): IgnoreChange {
  switch (event.type) {
    case "send":
      return now.state === "sending" ? now : { state: "sending" }
    case "saved":
      return now.state === "sending" ? { state: "none" } : now
    case "failed":
      return now.state === "sending"
        ? { state: "failed", message: event.message }
        : now
  }
}
