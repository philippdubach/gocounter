// The dialog with recovery codes. The codes are shown once, and the dialog
// closes only by its button.
//
//   hidden ──show codes──▶ shown
//   shown ──show codes──▶ shown (the newer codes replace the old)
//   shown ──hide──▶ hidden

export type Recovery =
  | { state: "hidden" }
  | { state: "shown"; codes: string[] }

export type RecoveryEvent = { type: "show"; codes: string[] } | { type: "hide" }

export function nextRecovery(now: Recovery, event: RecoveryEvent): Recovery {
  switch (event.type) {
    case "show":
      return { state: "shown", codes: event.codes }
    case "hide":
      return now.state === "hidden" ? now : { state: "hidden" }
  }
}
