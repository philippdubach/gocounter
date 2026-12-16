# State machines

Every part of GoCounter that can be in more than two situations, and what moves it on. The code is the authority; each section names the file.

## Dashboard

### Session: `ui/src/machines/session.ts`

From opening the page to the dashboard. Shown as `main[data-state]` until the state is `ready`; then `<main>` shows the report's state.

```mermaid
stateDiagram-v2
  [*] --> checking
  checking --> ready: sites
  checking --> signedOut: refused
  checking --> failed: failed
  failed --> retrying: check
  retrying --> ready: sites
  retrying --> signedOut: refused
  retrying --> failed: failed
  signedOut --> signingIn: submit
  rejected --> signingIn: submit
  signingIn --> ready: sites
  signingIn --> rejected: failed, or refused (no cookie)
  ready --> signedOut: refused (signed out or expired)
  ready --> failed: failed (signing out did not work)
  ready --> signedOut: signIn (a guest of a public site)
```

`ready` holds the viewer: the owner, or a guest who can read the public sites. A guest answer while `signingIn` means the browser dropped the cookie, so it leads to `rejected`.

### Report: `ui/src/machines/report.ts`

What is on screen while views load and refresh. `ui/src/lib/use-report.ts` sends the requests: the next refresh starts one minute after the last answer, and a hidden tab waits until someone looks at it.

```mermaid
stateDiagram-v2
  [*] --> loading
  loading --> shown: loaded
  loading --> failed: failed
  shown --> switching: open another view
  switching --> shown: loaded, or back to the last view
  switching --> failed: failed
  shown --> stale: a refresh failed
  stale --> retrying: retry
  stale --> shown: loaded
  retrying --> shown: loaded
  retrying --> stale: failed
  failed --> loading: retry
  failed --> shown: loaded, or back to the last view
```

Opening another view from `stale`, `retrying` or `failed` also leads to `switching`, or to `loading` if there are no earlier numbers. An answer for a view that is no longer open changes nothing.

`contentOf` in the same file decides what a loaded view shows: `setup` (no visit ever), `noMatch` (filters exclude everything), `noVisits` (empty period) or `report`.

### Period menu: `ui/src/machines/date-range.ts`

```mermaid
stateDiagram-v2
  [*] --> closed
  closed --> pickingFirst: open
  pickingFirst --> pickingLast: pick
  pickingLast --> closed: pick (applies the range)
  pickingFirst --> closed: close
  pickingLast --> closed: close (forgets the first day)
```

### Edit: `ui/src/machines/edit.ts`

A dialog that changes something on the server: deleting or merging a page, a goal, a note. `ui/src/lib/use-edit.ts` sends the request; the dialog carries the state.

```mermaid
stateDiagram-v2
  [*] --> closed
  closed --> asking: open
  asking --> working: submit
  failed --> working: submit
  working --> closed: done
  working --> failed: failed
  asking --> closed: close
  failed --> closed: close
```

While `working`, the dialog cannot be closed, because the change may already be made.

### Answer: `ui/src/lib/use-answer.ts`

One request of a single panel: the comparison of first days and the search terms.

```mermaid
stateDiagram-v2
  [*] --> loading
  loading --> shown: loaded
  loading --> failed: failed
  shown --> loading: another address
  failed --> loading: another address
```

An answer for an earlier address changes nothing.

### Choices without rules

| What | States | Where |
|---|---|---|
| Search | `closed`, `open` with its text | `palette.tsx` |
| Copy button | `idle`, `copied` for two seconds, `failed` | `no-data.tsx` |
| Chart | `empty`, `chart`, `table` | `metrics-chart.tsx` |
| Period | `preset` (moves with today), `range` (fixed days) | `lib/stats.ts` |

The address bar holds the site, period and filters, so the back button undoes a filter. Plain on/off switches, such as "show more", stay booleans.

## Tracking script: `ui/public/script.js`

```mermaid
stateDiagram-v2
  [*] --> waiting: prerendered
  [*] --> reading: opened
  [*] --> skipped: opened, but gocounterPage said no
  waiting --> reading: shown
  waiting --> skipped: shown, but gocounterPage said no
  reading --> moving: the address changed
  skipped --> moving: the address changed
  moving --> moving: it changed again
  moving --> reading: 100 ms passed, or the page was hidden
  moving --> skipped: the same, but gocounterPage said no
```

In `skipped`, nothing is sent. After `moving`, a different address starts a new view; the same one continues the old one. Reading time and scroll depth count only in `reading`, while the page is visible and the last input was less than a minute ago. The browser already tracks visibility, so the script does not keep a copy of it.

## Server

### Program: `serve` in `main.go`

```mermaid
stateDiagram-v2
  [*] --> starting
  starting --> listening: address is bound
  starting --> [*]: error
  listening --> stopping: first Ctrl-C or SIGTERM
  stopping --> stopped: requests finished, or 8 seconds passed
  stopping --> [*]: second signal
  stopped --> [*]
```

`listening`, `stopping` and `stopped` are log lines. After `stopped`, every acknowledged hit is on disk.

### Store: `store.go`

```mermaid
stateDiagram-v2
  [*] --> open
  open --> closing: Close
  closing --> closed: queued rows are written
```

`Save` returns `errClosed` once closing has begun, and the tracking endpoint answers 503.

### Single steps

- Restoring an export, deleting a page and merging one are each a single transaction too.
- An import replaces the earlier one from the same time in one transaction: either all rows change or none.
- A hit is a `view`, an `event`, an `engage` or a `speed` (`hitKind` in `ingest.go`).
- A goal is reached by an `event` or a `page` (`goalKind` in `goals.go`).
- A weekly report counts as sent only after the mail server has taken it. After an error, GoCounter tries again an hour later.
