// Who is looking, from opening the page to the dashboard.
//
//   checking ──sites──────▶ ready
//   checking ──refused────▶ signedOut ──submit──▶ signingIn ──sites──▶ ready
//   checking ──failed─────▶ failed    ──check───▶ retrying
//   signingIn ─refused/failed▶ rejected ──submit──▶ signingIn
//   ready ────refused─────▶ signedOut   (signed out, or the sign-in expired)
//   ready ────failed──────▶ failed      (signing out did not work)

export type Session =
  | { state: "checking" }
  | { state: "failed"; message: string }
  | { state: "retrying"; message: string }
  | { state: "signedOut" }
  | { state: "signingIn" }
  | { state: "rejected"; message: string }
  | { state: "ready"; sites: string[] }

export type SessionEvent =
  | { type: "check" } // Try again after a failure.
  | { type: "submit" } // The password was sent.
  | { type: "sites"; sites: string[] } // The server knows us.
  | { type: "refused" } // It does not.
  | { type: "failed"; message: string } // Wrong password or no usable answer.

export function nextSession(now: Session, event: SessionEvent): Session {
  const signingIn = now.state === "signingIn"
  switch (event.type) {
    case "check":
      return now.state === "failed" ? { ...now, state: "retrying" } : now
    case "submit":
      return now.state === "signedOut" || now.state === "rejected"
        ? { state: "signingIn" }
        : now
    case "sites":
      return { state: "ready", sites: event.sites }
    case "refused":
      // The password was right, but the next request came without the cookie.
      return signingIn
        ? {
            state: "rejected",
            message:
              "The browser did not keep the sign-in. Allow cookies for this site.",
          }
        : { state: "signedOut" }
    case "failed":
      return {
        state: signingIn ? "rejected" : "failed",
        message: event.message,
      }
  }
}
