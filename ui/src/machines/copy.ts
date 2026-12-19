// The Copy button beside a block of text.
//
//   idle ──copied──▶ copied ──reset (two seconds)──▶ idle
//   idle, copied ──failed──▶ failed   (stays until the next try)
//
// A new copy always replaces the last result. The timeout only clears a copy
// that still stands, so a late reset cannot wipe a newer failure.

export type Copy =
  | { state: "idle" }
  | { state: "copied" }
  | { state: "failed" }

export type CopyEvent =
  { type: "copied" } | { type: "failed" } | { type: "reset" }

export function nextCopy(now: Copy, event: CopyEvent): Copy {
  switch (event.type) {
    case "copied":
      return { state: "copied" }
    case "failed":
      return { state: "failed" }
    case "reset":
      return now.state === "copied" ? { state: "idle" } : now
  }
}
