// A dialog that changes something on the server: deleting or merging a page,
// goals, notes. The subject says what it is about.
//
//   closed ──open──▶ asking ──submit──▶ working ──done────▶ closed
//                    failed ──submit──▶ working ──failed──▶ failed
//   asking, failed ──close──▶ closed   (working cannot be closed: it may be done)
//
// closed keeps the last subject, so that the words stay in place while the dialog
// fades out. opened counts the openings: each one gets a fresh form, and a failed
// one keeps what was typed.

export type Task = "save" | "delete" | "merge"

export type Edit<T> = { subject: T; opened: number } & (
  | { state: "closed" }
  | { state: "asking" }
  | { state: "working"; task: Task }
  | { state: "failed"; message: string }
)

export type EditEvent<T> =
  | { type: "open"; subject: T }
  | { type: "close" }
  | { type: "submit"; task: Task }
  | { type: "done" }
  | { type: "failed"; message: string }

export function nextEdit<T>(now: Edit<T>, event: EditEvent<T>): Edit<T> {
  const { subject, opened } = now
  switch (event.type) {
    case "open":
      return now.state === "closed"
        ? { state: "asking", subject: event.subject, opened: opened + 1 }
        : now
    case "close":
      return now.state === "working"
        ? now
        : { state: "closed", subject, opened }
    case "submit":
      return now.state === "asking" || now.state === "failed"
        ? { state: "working", subject, opened, task: event.task }
        : now
    case "done":
      return now.state === "working"
        ? { state: "closed", subject, opened }
        : now
    case "failed":
      return now.state === "working"
        ? { state: "failed", subject, opened, message: event.message }
        : now
  }
}
