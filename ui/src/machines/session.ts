// Who is looking, from opening the page to the dashboard.
//
//   checking ──sites──────▶ ready
//   checking ──refused────▶ signedOut ──submit──▶ signingIn ──sites──▶ ready
//   checking ──failed─────▶ failed    ──check───▶ retrying
//   signingIn ─refused/failed▶ rejected ──submit──▶ signingIn
//   ready ────refused─────▶ signedOut   (signed out, or the sign-in expired)
//   ready ────failed──────▶ failed      (signing out did not work)
//   ready ────signIn──────▶ signedOut   (a guest of a public site wants to)
//
// A guest who signs in but comes back as a guest lost the cookie: rejected.

// The owner sees and changes everything. Guests read the public sites.
export type Viewer = { owner: boolean; sites: string[] }

export type Session =
  | { state: "checking" }
  | { state: "failed"; message: string }
  | { state: "retrying"; message: string }
  | { state: "signedOut" }
  | { state: "signingIn" }
  | { state: "rejected"; message: string }
  | { state: "ready"; viewer: Viewer }

export type SessionEvent =
  | { type: "check" } // Try again after a failure.
  | { type: "submit" } // The password was sent.
  | { type: "sites"; viewer: Viewer } // The server has something to show us.
  | { type: "signIn" } // A guest asks for the sign-in form.
  | { type: "refused" } // It does not.
  | { type: "failed"; message: string } // Wrong password or no usable answer.

// The password was right, but the next request came without the cookie.
const noCookie: Session = {
  state: "rejected",
  message: "The browser did not keep the sign-in. Allow cookies for this site.",
}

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
      return signingIn && !event.viewer.owner
        ? noCookie
        : { state: "ready", viewer: event.viewer }
    case "signIn":
      return now.state === "ready" && !now.viewer.owner
        ? { state: "signedOut" }
        : now
    case "refused":
      return signingIn ? noCookie : { state: "signedOut" }
    case "failed":
      return {
        state: signingIn ? "rejected" : "failed",
        message: event.message,
      }
  }
}
