// The Search Console key, as the server reports it, and what the last change
// in Settings did.
//
// Where the key comes from:
//
//   none    no key; the owner may add one
//   stored  added in Settings and kept in the database; the owner may replace or remove it
//   flag    given with -search-console when the server started; only there can it change
//
// The last change:
//
//   none ──send──▶ sending ──cleared──▶ none
//                    sending ──failed──▶ failed ──send──▶ sending
//   none, failed ──added──▶ added ──send──▶ sending
//   added ──added──▶ added
//
// Only a removal is sending. A key is added or replaced in a dialog, which has
// states of its own (edit.ts) and asks for the password; "added" comes from
// there. While sending, nothing else changes, and the buttons are disabled too.

export type SearchKey =
  | { state: "none"; account: ""; sites: string[]; missing: string[] }
  | { state: "stored"; account: string; sites: string[]; missing: string[] }
  | { state: "flag"; account: string; sites: string[]; missing: string[] }

export type KeyChange =
  | { state: "none" }
  | { state: "sending" }
  | { state: "added"; account: string; sites: string[] }
  | { state: "failed"; message: string }

export type KeyChangeEvent =
  | { type: "send" }
  | { type: "added"; account: string; sites: string[] }
  | { type: "cleared" }
  | { type: "failed"; message: string }

export function nextKeyChange(
  now: KeyChange,
  event: KeyChangeEvent
): KeyChange {
  switch (event.type) {
    case "send":
      return now.state === "sending" ? now : { state: "sending" }
    case "added":
      return now.state === "sending"
        ? now
        : { state: "added", account: event.account, sites: event.sites }
    case "cleared":
      return now.state === "sending" ? { state: "none" } : now
    case "failed":
      return now.state === "sending"
        ? { state: "failed", message: event.message }
        : now
  }
}
