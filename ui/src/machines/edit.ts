// A dialog that changes something on the server: deleting or merging a page,
// goals, notes. The subject says what it is about.
//
//   closed ──open──▶ asking ──submit──▶ working ──done────▶ closed
//                    failed ──submit──▶ working ──failed──▶ failed
//   asking, failed ──close──▶ closed   (working cannot be closed: it may be done)

export type Edit<T> =
  | { state: "closed" }
  | { state: "asking"; subject: T }
  | { state: "working"; subject: T }
  | { state: "failed"; subject: T; message: string }

export type EditEvent<T> =
  | { type: "open"; subject: T }
  | { type: "close" }
  | { type: "submit" }
  | { type: "done" }
  | { type: "failed"; message: string }

export function nextEdit<T>(now: Edit<T>, event: EditEvent<T>): Edit<T> {
  switch (event.type) {
    case "open":
      return now.state === "closed"
        ? { state: "asking", subject: event.subject }
        : now
    case "close":
      return now.state === "working" ? now : { state: "closed" }
    case "submit":
      return now.state === "asking" || now.state === "failed"
        ? { state: "working", subject: now.subject }
        : now
    case "done":
      return now.state === "working" ? { state: "closed" } : now
    case "failed":
      return now.state === "working"
        ? { state: "failed", subject: now.subject, message: event.message }
        : now
  }
}
