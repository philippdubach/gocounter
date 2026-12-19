// What the search terms panel shows once its answer arrives.
//
//   notConnected  Google Search Console has no key
//   nothing       connected, but Google has no search terms for this view
//   terms         the terms to show
//
// Not connected wins over no terms: a missing key is what the owner can fix.

export type TermsContent =
  | { state: "notConnected" }
  | { state: "nothing" }
  | { state: "terms" }

export function termsContentOf(found: {
  connected: boolean
  terms: readonly unknown[]
}): TermsContent {
  if (!found.connected) return { state: "notConnected" }
  return found.terms.length ? { state: "terms" } : { state: "nothing" }
}
