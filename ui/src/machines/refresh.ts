// When the dashboard asks for its numbers. machines/report.ts says what it shows
// meanwhile.
//
//   asking   a request is on its way
//   resting  the numbers are new; the next request goes out after a minute
//   away     a minute has passed, but nobody looks at the tab
//
//   asking  ──answered──▶ resting ──due──▶ asking, or away in a hidden tab
//   away    ──seen──────▶ asking
//   any     ──ask───────▶ asking   (another view, a retry, or after an edit)
//
// asked counts the requests, and each new count sends one. So asking again while
// a request is on its way replaces that one: it may miss the change that was the
// reason to ask.

export type Refresh =
  | { state: "asking"; asked: number }
  | { state: "resting"; asked: number }
  | { state: "away"; asked: number }

export type RefreshEvent =
  | { type: "ask" }
  | { type: "answered" } // Also with an error.
  | { type: "due"; hidden: boolean }
  | { type: "seen" }

export function nextRefresh(now: Refresh, event: RefreshEvent): Refresh {
  const { asked } = now
  switch (event.type) {
    case "ask":
      return { state: "asking", asked: asked + 1 }
    case "answered":
      return now.state === "asking" ? { state: "resting", asked } : now
    case "due":
      if (now.state !== "resting") return now
      return event.hidden
        ? { state: "away", asked }
        : { state: "asking", asked: asked + 1 }
    case "seen":
      return now.state === "away" ? { state: "asking", asked: asked + 1 } : now
  }
}
