// Who is looking, from opening the page to the dashboard.
//
//   checking ──sites──────▶ ready
//   checking ──refused────▶ signedOut ──submit──▶ signingIn ──sites──▶ ready
//   checking ──failed─────▶ failed    ──check───▶ retrying
//   signingIn ─refused/failed▶ rejected ──submit──▶ signingIn
//   ready ────settings───▶ ready       (the owner changed a setting)
//   ready ────refused─────▶ signedOut   (the sign-in expired)
//   ready ────signOut─────▶ signingOut  (the dashboard stays, but takes no clicks)
//   signingOut ──refused──▶ signedOut
//   signingOut ──failed───▶ failed      (still signed in, and says so)
//   ready ────signIn──────▶ signedOut   (a guest of a public site wants to)
//   signedOut, rejected ──back──▶ ready   (the guest changed their mind)
//
// With authenticator codes on, the right password leads to a second step:
//
//   signingIn ────codeNeeded────▶ codeNeeded ───submit──▶ checkingCode
//   checkingCode ─sites─────────▶ ready
//   checkingCode ─failed────────▶ codeRejected ─submit──▶ checkingCode
//   codeNeeded, codeRejected ──back──▶ ready   (that guest)
//
// A guest who signs in but comes back as a guest lost the cookie: rejected.

import type { PresetKey } from "@/lib/stats"
import type { ThemeKey } from "@/lib/colors"

// What the owner chose: the period the dashboard opens with, the form of its chart,
// whether it begins with a summary in words, and the order of its parts and
// those left out, as lib/parts.ts reads them.
export type Settings = {
  period: PresetKey
  chart: "line" | "bars"
  bars: "joined" | "apart" // Whether the bars of the chart touch.
  // Beside visitors in a list, where a narrow screen has room for one.
  column: "goal" | "finished" | "reading" | "change"
  sort: "views" | "visitors" // Of the list of pages.
  summary: "shown" | "hidden"
  order: string
  hidden: string
  theme: ThemeKey
}

// The owner sees and changes everything. Guests read the public sites.
export type Viewer = {
  owner: boolean
  sites: string[]
  settings: Settings
  version?: string // Of the program; only the owner learns it.
}

export type Session =
  | { state: "checking" }
  | { state: "failed"; message: string }
  | { state: "retrying"; message: string }
  // guest is who was reading before the form opened, and can go back to it.
  | { state: "signedOut"; guest?: Viewer }
  | { state: "signingIn"; guest?: Viewer }
  | { state: "rejected"; guest?: Viewer; message: string }
  | { state: "codeNeeded"; guest?: Viewer }
  | { state: "checkingCode"; guest?: Viewer }
  | { state: "codeRejected"; guest?: Viewer; message: string }
  | { state: "ready"; viewer: Viewer }
  | { state: "signingOut"; viewer: Viewer }

// The states that show the sign-in form.
export type SigningIn = Extract<
  Session,
  {
    state:
      | "signedOut"
      | "signingIn"
      | "rejected"
      | "codeNeeded"
      | "checkingCode"
      | "codeRejected"
  }
>

export const inCodeStep = ({ state }: Session) =>
  state === "codeNeeded" || state === "checkingCode" || state === "codeRejected"

export type SessionEvent =
  | { type: "check" } // Try again after a failure.
  | { type: "submit" } // The password, a code or a passkey was sent.
  | { type: "codeNeeded" } // The password is right but not enough.
  | { type: "sites"; viewer: Viewer } // The server has something to show us.
  | { type: "signOut" } // The owner leaves.
  | { type: "signIn" } // A guest asks for the sign-in form.
  | { type: "back" } // And closes it again.
  | { type: "settings"; settings: Partial<Settings> } // Saved by the owner.
  | { type: "refused" } // It does not.
  | { type: "failed"; message: string } // Wrong password or no usable answer.

// The password was right, but the next request came without the cookie.
// The page passes the sentence in its language; this one is for the tests.
export const noCookieMessage =
  "The browser did not keep the sign-in. Allow cookies for this site."

const noCookie = (message: string, guest?: Viewer): Session => ({
  state: "rejected",
  guest,
  message,
})

// The server is looking at what was sent.
const waiting = (now: Session) =>
  now.state === "signingIn" || now.state === "checkingCode"

export function nextSession(
  now: Session,
  event: SessionEvent,
  cookieMessage = noCookieMessage
): Session {
  switch (event.type) {
    case "check":
      return now.state === "failed" ? { ...now, state: "retrying" } : now
    case "submit":
      switch (now.state) {
        case "signedOut":
        case "rejected":
          return { state: "signingIn", guest: now.guest }
        case "codeNeeded":
        case "codeRejected":
          return { state: "checkingCode", guest: now.guest }
        default:
          return now
      }
    case "codeNeeded":
      return now.state === "signingIn" || now.state === "checkingCode"
        ? { state: "codeNeeded", guest: now.guest }
        : now
    case "sites":
      return waiting(now) && !event.viewer.owner
        ? noCookie(cookieMessage, event.viewer)
        : { state: "ready", viewer: event.viewer }
    case "settings":
      return now.state === "ready" || now.state === "signingOut"
        ? {
            ...now,
            viewer: {
              ...now.viewer,
              settings: { ...now.viewer.settings, ...event.settings },
            },
          }
        : now
    case "signOut":
      return now.state === "ready"
        ? { state: "signingOut", viewer: now.viewer }
        : now
    case "signIn":
      return now.state === "ready" && !now.viewer.owner
        ? { state: "signedOut", guest: now.viewer }
        : now
    case "back":
      return "guest" in now && now.guest && !waiting(now)
        ? { state: "ready", viewer: now.guest }
        : now
    case "refused":
      return waiting(now) ? noCookie(cookieMessage) : { state: "signedOut" }
    case "failed":
      switch (now.state) {
        case "signingIn":
          return { ...now, state: "rejected", message: event.message }
        case "checkingCode":
          return { ...now, state: "codeRejected", message: event.message }
        default:
          return { state: "failed", message: event.message }
      }
  }
}
