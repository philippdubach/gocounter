// The screen the address asks for. Settings are for the owner only, so a guest
// who follows a link to `?screen=settings` stays on the dashboard.
//
//   dashboard ⇄ settings: the owner opens or closes Settings
//   anything → dashboard: a guest

export type Screen =
  | { state: "dashboard" }
  | { state: "settings" }

export function screenOf(search: string, owner: boolean): Screen {
  if (!owner) return { state: "dashboard" }
  const screen = new URLSearchParams(search).get("screen")
  return { state: screen === "settings" ? "settings" : "dashboard" }
}
