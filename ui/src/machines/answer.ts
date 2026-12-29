// One request of a single panel, such as the comparison of first days.
//
//   idle        nothing to ask yet
//   loading     nothing to show yet
//   shown       the answer to the open question
//   refreshing  the same question is asked again, because something changed; its
//               answer stays as it is
//   switching   another question is asked; the last answer stays, dimmed
//   failed      the open question got no answer
//
//   idle, loading ──ask──▶ loading     shown, refreshing, switching ──ask──▶ switching
//   loading, refreshing, switching ──loaded──▶ shown    ──failed──▶ failed
//   shown ──retry──▶ refreshing        failed ──ask, retry──▶ loading
//   any ──ask nothing──▶ idle
//
// url names the question. Answers to another one are ignored.
//
// asked counts the requests, and each new count sends one. So a retry while a
// request is on its way replaces that one: it may miss the last change.

export type Answer<T> = { asked: number } & (
  | { state: "idle"; url: null }
  | { state: "loading"; url: string }
  | { state: "shown"; url: string; data: T }
  | { state: "refreshing"; url: string; data: T }
  | { state: "switching"; url: string; data: T }
  | { state: "failed"; url: string; message: string }
)

export type AnswerEvent<T> =
  | { type: "ask"; url: string | null }
  | { type: "loaded"; url: string; data: T }
  | { type: "failed"; url: string; message: string }
  | { type: "retry" }

export function firstAnswer<T>(url: string | null): Answer<T> {
  return url === null
    ? { state: "idle", url, asked: 0 }
    : { state: "loading", url, asked: 1 }
}

export function nextAnswer<T>(
  now: Answer<T>,
  event: AnswerEvent<T>
): Answer<T> {
  const asked = now.asked + 1
  switch (event.type) {
    case "ask": {
      const { url } = event
      if (url === now.url) return now
      if (url === null) return { state: "idle", url, asked: now.asked }
      return "data" in now
        ? { state: "switching", url, data: now.data, asked }
        : { state: "loading", url, asked }
    }
    case "loaded": {
      const { url, data } = event
      return url === now.url
        ? { state: "shown", url, data, asked: now.asked }
        : now
    }
    case "failed": {
      const { url, message } = event
      return url === now.url
        ? { state: "failed", url, message, asked: now.asked }
        : now
    }
    case "retry":
      switch (now.state) {
        case "idle":
          return now
        case "loading":
        case "refreshing":
        case "switching":
          return { ...now, asked }
        case "shown":
          return { ...now, state: "refreshing", asked }
        case "failed":
          return { state: "loading", url: now.url, asked }
      }
  }
}

// The answer to the open question, or undefined while there is none. While
// switching, the data on screen still answers the question before.
export function openAnswer<T>(now: Answer<T>): T | undefined {
  switch (now.state) {
    case "shown":
    case "refreshing":
      return now.data
    case "idle":
    case "loading":
    case "switching":
    case "failed":
      return undefined
  }
}
