// One request of a single panel, such as the comparison of first days.
//
//   idle       nothing to ask yet
//   loading    nothing to show yet
//   shown      the answer to the open question
//   switching  another question is asked; the last answer stays, dimmed
//   failed     the open question got no answer
//
//   idle, loading ──ask──▶ loading     shown, switching ──ask──▶ switching
//   loading, switching ──loaded──▶ shown    ──failed──▶ failed
//   failed ──ask, retry──▶ loading          any ──ask nothing──▶ idle
//
// url names the question. Answers to another one are ignored.

export type Answer<T> =
  | { state: "idle"; url: null }
  | { state: "loading"; url: string }
  | { state: "shown"; url: string; data: T }
  | { state: "switching"; url: string; data: T }
  | { state: "failed"; url: string; message: string }

export type AnswerEvent<T> =
  | { type: "ask"; url: string | null }
  | { type: "loaded"; url: string; data: T }
  | { type: "failed"; url: string; message: string }
  | { type: "retry" }

export function nextAnswer<T>(
  now: Answer<T>,
  event: AnswerEvent<T>
): Answer<T> {
  switch (event.type) {
    case "ask": {
      const { url } = event
      if (url === now.url) return now
      if (url === null) return { state: "idle", url }
      return "data" in now
        ? { state: "switching", url, data: now.data }
        : { state: "loading", url }
    }
    case "loaded":
      return event.url === now.url
        ? { state: "shown", url: event.url, data: event.data }
        : now
    case "failed":
      return event.url === now.url
        ? { state: "failed", url: event.url, message: event.message }
        : now
    case "retry":
      return now.state === "failed" ? { state: "loading", url: now.url } : now
  }
}
