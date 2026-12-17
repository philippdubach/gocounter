// Verifying one site for the Search Console account with a DNS record.
//
//   idle      nothing asked yet, or asking for the record failed (message)
//   asking    GoCounter asks Google for the record
//   shown     the record is on screen; the last check may have failed (message)
//   checking  Google looks the record up
//   verified  the account owns the site
//
//   idle ──ask──▶ asking ──record──▶ shown ──check──▶ checking ──verified──▶ verified
//   asking ──failed──▶ idle            checking ──failed──▶ shown
//
// Other events change nothing, so a second click while waiting does no harm.

export type Dns =
  | { state: "idle"; message: string }
  | { state: "asking" }
  | { state: "shown"; record: string; message: string }
  | { state: "checking"; record: string }
  | { state: "verified" }

export type DnsEvent =
  | { type: "ask" }
  | { type: "record"; record: string }
  | { type: "check" }
  | { type: "verified" }
  | { type: "failed"; message: string }

export function nextDns(now: Dns, event: DnsEvent): Dns {
  switch (event.type) {
    case "ask":
      return now.state === "idle" ? { state: "asking" } : now
    case "record":
      return now.state === "asking"
        ? { state: "shown", record: event.record, message: "" }
        : now
    case "check":
      return now.state === "shown"
        ? { state: "checking", record: now.record }
        : now
    case "verified":
      return now.state === "checking" ? { state: "verified" } : now
    case "failed":
      switch (now.state) {
        case "asking":
          return { state: "idle", message: event.message }
        case "checking":
          return { state: "shown", record: now.record, message: event.message }
        case "idle":
        case "shown":
        case "verified":
          return now
      }
  }
}
