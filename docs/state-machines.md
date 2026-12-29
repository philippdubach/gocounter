# State machines

Every part of GoCounter that can be in more than two situations, and what moves it on. Where this page and the code differ, the code is right. Each section names its file.

## Dashboard

### Session: `ui/src/machines/session.ts`

From opening the page to the dashboard. `<main>` carries this state in `data-state` until it is `ready`, and the report's state after that. The wrapper of the dashboard carries `ready` or `signingOut` in `data-session`.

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
  signingIn --> codeNeeded: codeNeeded (the password was right)
  codeNeeded --> checkingCode: submit
  codeRejected --> checkingCode: submit
  checkingCode --> ready: sites
  checkingCode --> codeRejected: failed
  checkingCode --> rejected: refused (no cookie)
  ready --> ready: settings (the owner saved one)
  ready --> signedOut: refused (the sign-in expired)
  ready --> signingOut: signOut
  signingOut --> signedOut: refused (signed out)
  signingOut --> failed: failed (still signed in, and the message says so)
  ready --> signedOut: signIn (a guest of a public site)
  signedOut --> ready: back (that guest)
  rejected --> ready: back (that guest)
  codeNeeded --> ready: back (that guest)
  codeRejected --> ready: back (that guest)
```

The last three states of signing in exist only while authenticator codes are on. A passkey goes the same way as a password: `submit`, then `sites` or `failed`. It needs no code.

`ready` holds the viewer: the owner, or a guest who can read the public sites. A guest answer while `signingIn` or `checkingCode` means the browser dropped the cookie, so it leads to `rejected`. The form remembers the guest who opened it, so that they can go back.

While `signingOut`, the dashboard stays on screen, dimmed, and takes no clicks.

If the sign-in ends while a dialog or panel is open, its message says so and the typed text stays. The next refresh opens the sign-in form.

### Report: `ui/src/machines/report.ts`

What is on screen while views load and refresh. `ui/src/lib/use-report.ts` sends the requests, at the times that the next machine gives.

```mermaid
stateDiagram-v2
  [*] --> loading
  loading --> shown: loaded
  loading --> failed: failed
  shown --> switching: open another view
  shown --> shown: open a view seen a moment ago
  switching --> shown: loaded, or back to a view seen
  switching --> failed: failed
  shown --> stale: a refresh failed
  stale --> retrying: retry
  stale --> shown: loaded
  retrying --> shown: loaded
  retrying --> stale: failed
  failed --> loading: retry
  failed --> shown: loaded, or back to a view seen
```

Opening another view from `stale`, `retrying` or `failed` also leads to `shown` if it was seen a moment ago, else to `switching`, or to `loading` if there are no earlier numbers. An answer for a view that is no longer open changes nothing.

`seen` holds the last ten answers of the last five minutes, in the memory of the page. A view among them is `shown` at once, and its request goes out as for any other view: new numbers replace the old ones, and a failure leads to `stale`, which says how old they are. Every edit in a dialog empties `seen`, and signing out drops it with the whole dashboard.

`contentOf` in the same file decides what a loaded view shows: `setup` (no visit ever), `noMatch` (filters exclude everything), `noVisits` (empty period) or `report`.

### Refresh: `ui/src/machines/refresh.ts`

When the dashboard asks for its numbers, whatever is on screen meanwhile. `<main>` carries this state in `data-refresh`.

```mermaid
stateDiagram-v2
  [*] --> asking
  asking --> resting: answered, also with an error
  resting --> asking: due (a minute later)
  resting --> away: due, but the tab is hidden
  away --> asking: seen
  asking --> asking: ask (replaces the request on its way)
  resting --> asking: ask
  away --> asking: ask
```

`ask` comes with another view, a retry, or an edit. `asked` counts the requests, and each new count sends one. After an edit, `data-state` is still `shown` with the numbers from before it; the new ones are there once `data-refresh` has gone from `asking` to `resting`.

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

A dialog that changes something on the server: deleting or merging a page, a goal, a note, and how to sign in. `ui/src/lib/use-edit.ts` sends the request; the dialog carries the state.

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

While `working`, the dialog cannot be closed, because the change may already be made; `task` says which button was pressed. `opened` counts the openings and is the form's key: each opening starts with a fresh form, and a failed one keeps what was typed.

### Saving: `ui/src/machines/saving.ts`

Settings saves each choice as it is made. `ui/src/lib/use-saving.ts` sends one request at a time, so that the last choice is also the last to arrive; the status beside the heading carries the state.

```mermaid
stateDiagram-v2
  [*] --> saved
  saved --> saving: change
  saving --> saving: change (waits for the request on its way)
  saving --> saving: done (sends what waited)
  saving --> saved: done
  saving --> failed: failed
  failed --> saving: retry, or change
```

A failure keeps every choice that did not arrive, and the next try sends them together. The settings page shows each choice at once, before the server has it: `unsaved` in the same file adds those that did not arrive yet to those that did.

The dashboard holds this state, not the settings page. So a choice that waits is also sent after someone leaves the page, and one that failed is still there on coming back.

### Answer: `ui/src/machines/answer.ts`

One request of a single panel: the comparison of first days, the search terms, the parts below a chosen point of the chart, and how many hits a page has. `ui/src/lib/use-answer.ts` sends it; `components/answer-panel.tsx` draws the states.

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> loading: ask
  loading --> shown: loaded
  loading --> failed: failed
  shown --> refreshing: retry (something changed)
  refreshing --> shown: loaded
  refreshing --> failed: failed
  shown --> switching: ask something else
  refreshing --> switching: ask something else
  switching --> shown: loaded
  switching --> failed: failed
  failed --> loading: retry, or ask something else
```

Asking nothing leads back to `idle` from anywhere. An answer to an earlier question changes nothing.

While `refreshing`, the panel stays as it is; while `switching`, it is dimmed, because its data answers the question before. `openAnswer` returns the data only if it answers the open question. `asked` counts the requests, as in Refresh. The parts below a chosen point ask again whenever the report has new numbers.

### DNS record: `ui/src/machines/dns.ts`

Verifying a site for the Search Console account, in Settings, when Google's "Add user" refuses the account. One per site that Google does not show to it.

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> asking: ask
  asking --> shown: record
  asking --> idle: failed (with the reason)
  shown --> checking: check
  checking --> verified: verified
  checking --> shown: failed (with the reason)
```

`verified` reloads the setting, and the site leaves the list of those to verify.

### Search palette: `ui/src/machines/palette.ts`

The box that filters the dashboard, chooses a period or switches sites. The search for a page to add to the first days uses the same machine. The command box carries `data-state="open"` while it is open. Opening always starts with an empty search; typing while closed changes nothing.

```mermaid
stateDiagram-v2
  [*] --> closed
  closed --> open: open
  open --> open: open (resets the search)
  open --> open: type
  open --> closed: close
```

### Copy button: `ui/src/machines/copy.ts`

The Copy button beside a block of text. `copied` clears itself after two seconds; `failed` stays until the next try, because the selected text is still there to copy by hand.

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> copied: copied
  copied --> idle: reset, two seconds later
  idle --> failed: failed
  copied --> failed: failed
  failed --> copied: copied
```

### Screen: `ui/src/machines/screen.ts`

The dashboard or Settings, read from `?screen=settings`. Settings are for the owner only, so a guest who follows a link there stays on `dashboard`. The wrapper of the dashboard carries the screen in `data-screen`.

```mermaid
stateDiagram-v2
  [*] --> dashboard
  dashboard --> settings: the owner opens Settings
  settings --> dashboard: close Settings
  dashboard --> dashboard: a guest asks for settings
  settings --> dashboard: a guest asks for settings
```

### Open row: `ui/src/machines/open-row.ts`

One row open at a time in a list: a page with its sources, a source with its pages, or a search term with its pages. Toggling the open row closes it; toggling another row opens that one and closes the last.

```mermaid
stateDiagram-v2
  [*] --> closed
  closed --> open: toggle a row
  open --> closed: toggle the open row, or close
  open --> open: toggle another row
```

### Recovery codes: `ui/src/machines/recovery.ts`

The dialog with recovery codes. They are shown once, and the dialog has no close button; the button below them hides it.

```mermaid
stateDiagram-v2
  [*] --> hidden
  hidden --> shown: show codes
  shown --> shown: show new codes
  shown --> hidden: hide
```

### Search Console key: `ui/src/machines/search-key.ts`

Where the key comes from, as the server says: `none`, `stored` or `flag`. Settings shows that state through the answer panel. What the last change did is a second machine, carried in `data-state` on the setting's item. `sending` is a removal: nothing else changes meanwhile, and the buttons are disabled too. A key is added or replaced in a dialog (`edit.ts`) that asks for the password, and `added` comes from there.

```mermaid
stateDiagram-v2
  [*] --> none
  none --> sending: send
  added --> sending: send
  failed --> sending: send
  none --> added: added
  failed --> added: added
  added --> added: added
  sending --> none: cleared
  sending --> failed: failed
```

### Addresses left out: `ui/src/machines/ignore.ts`

Saving the list of addresses in Settings. The setting carries the change in `data-state`; a click while `sending` changes nothing.

```mermaid
stateDiagram-v2
  [*] --> none
  none --> sending: send
  failed --> sending: send
  sending --> none: saved
  sending --> failed: failed
```

### Chart: `ui/src/machines/chart.ts`

The main chart or its table. When nothing is measured it is `empty`, whatever form was chosen; the chosen form is remembered and comes back with the next metric that has values. The chart container carries the state in `data-state`.

A click on a bar or point puts its hour, day, week or month into the address as `at`. The chart, the summary and the numbers above it keep the whole period; every other part of the dashboard loads a second answer for `at` alone. `focusAfter` takes `at` away again when the click is on the point shown already. A tap on a touch screen does the same as a click.

```mermaid
stateDiagram-v2
  [*] --> empty
  empty --> empty: toggle (remembers the other form)
  empty --> chart: measured (chart was chosen)
  empty --> table: measured (table was chosen)
  chart --> table: toggle
  table --> chart: toggle
  chart --> empty: no data
  table --> empty: no data
```

### Search terms: `ui/src/machines/search-terms.ts`

What the panel shows after its answer arrives. Not connected wins over no terms, because the missing key is what the owner can fix.

```mermaid
stateDiagram-v2
  [*] --> notConnected: no key
  [*] --> nothing: connected, no terms
  [*] --> terms: connected, terms
```

### First days: `ui/src/machines/compare.ts`

The first-days chart starts on the `newest` pages from the answer. Adding or removing a page freezes the five colour slots into `chosen`; changing the number of days keeps either choice. The component is keyed by the site, so a site change starts again at `newest`.

```mermaid
stateDiagram-v2
  [*] --> newest
  newest --> chosen: place, add or remove
  chosen --> chosen: place, add or remove
  newest --> newest: span
  chosen --> chosen: span
```

### Broken parts: `Boundary` in `ui/src/components/failure.tsx`

`fine` until a part throws while it is drawn, then `broken`, with a button that loads the page again. The map has its own, because its code loads separately; another one holds the whole dashboard.

### Plain choices

These have no rules to break, so they stay plain values in their components. The period is already a sum type (`kind: "preset" | "range" | "hour"`) in `lib/stats.ts`, computed from the address on every render.

| What | Value | Where |
|---|---|---|
| Metric shown | one of the metrics above the chart | `metrics-chart.tsx` |
| Show more rows | on or off | `breakdown.tsx`, `search-terms.tsx` |
| Map and hours preview | a hovered country or hour, or none | `world-map.tsx`, `hours.tsx` |
| Goal kind | event or page, in the dialog | `goals.tsx` |
| Appearance | light, dark or system | `theme-provider.tsx` |
| Period | `preset` (moves with today), `range` (fixed days) or `hour` (one hour of a day) | `lib/stats.ts` |
| Point shown below the chart | a `range` or `hour` inside the period, or none | `lib/stats.ts` (`readFocus`) |

The address bar holds the site, period, point shown and filters, so the back button undoes a filter. Plain on/off switches, form fields and hover previews stay booleans or strings.

## Tracking script: `ui/public/script.js`

```mermaid
stateDiagram-v2
  [*] --> waiting: prerendered, or data-wait="person"
  [*] --> reading: opened
  [*] --> skipped: opened, but gocounterPage said no
  waiting --> reading: shown, and with data-wait="person" the first input
  waiting --> skipped: the same, but gocounterPage said no
  reading --> moving: the address changed
  skipped --> moving: the address changed
  moving --> moving: it changed again
  moving --> reading: 100 ms passed, or the page was hidden
  moving --> skipped: the same, but gocounterPage said no
```

In `waiting` and `skipped`, nothing is sent. After `moving`, a different address starts a new view; the same one continues the old one. Reading time and scroll depth count only in `reading`, while the page is visible and the last input was less than a minute ago. The browser already tracks visibility, so the script does not keep a copy of it.

### Page speed

The speed of the page that was loaded, held in `timing`.

```mermaid
stateDiagram-v2
  [*] --> off
  off --> loading: begun in the foreground
  loading --> left: hidden, or moved to another address
```

In `loading`, the largest part may still appear. In `left`, only reactions and jumps still count. A page opened in the background stays `off`.

## Server

### Program: `serve` in `internal/app/main.go`

```mermaid
stateDiagram-v2
  [*] --> starting
  starting --> listening: address is bound, database is open
  starting --> [*]: error
  listening --> stopping: first Ctrl-C or SIGTERM
  listening --> stopping: network error
  stopping --> stopped: requests finished, or 8 seconds passed
  stopping --> [*]: second signal
  stopped --> [*]
```

`listening`, `stopping` and `stopped` are log lines. While `starting`, GoCounter takes the address before it opens the database, so hits that come in between wait for their answer. After `stopped`, every acknowledged hit is on disk. The background jobs (mail, deleting old hits, keeping the index ready) end before the database closes, so a mail that went out is marked as sent, unless the database reports an error or the machine fails at that moment. Then it goes out once more.

### Store: `internal/app/store.go`

```mermaid
stateDiagram-v2
  [*] --> open
  open --> closing: Close
  closing --> closed: queued rows are written
```

`Save` returns `errClosed` once closing has begun, and the tracking endpoint answers 503.

### Room: `space` in `internal/app/space.go`

```mermaid
stateDiagram-v2
  [*] --> room
  room --> full: less than 200 MB free, or the database reached -max-gb
  full --> room: hits were deleted, or the disk has space again
  room --> unknown: the disk or the database did not answer
  full --> unknown: the same
  unknown --> room: an answer again
  unknown --> full: an answer again
```

GoCounter looks at most every ten seconds, or sooner once 20 MB of hits were added. While `unknown`, hits are counted. On a system where GoCounter cannot ask the disk at all, the server starts only with `-max-gb`, and that limit alone decides. While `full`, `Save` returns `errFull` and the tracking endpoint answers 503. The dashboard, settings and deleting go on. The log names each change.

The file of the database never shrinks, so room inside it, where hits were deleted, counts as free. Of the disk itself, 50 MB must stay free all the same. DuckDB gives that room back only with a checkpoint; before `fullBecause` calls the database full, it makes one and looks again. An import runs without `-max-gb` and stops only for the disk.

### Index: `slotState` in `internal/app/index.go`

One per site, in memory. The dashboard is counted from it in `ready` and `renewing`; in any other state, SQL gives the same numbers, only slower. SQL also answers a view that needs more than 256 MB for its medians. Only the methods of `siteSlot` change the state.

```mermaid
stateDiagram-v2
  [*] --> none
  none --> building: the server started, someone opens the dashboard, or -keep-days deleted hits
  building --> ready: all hits are read
  building --> building: texts are too heavy (again with half the hits), or two have one hash (again with a slower one)
  building --> none: the database failed
  ready --> ready: new hits are added
  ready --> renewing: it is stale or has grown too large, at the next view or after ten minutes
  renewing --> ready: all hits are read, or the database failed and the old one stays
  ready --> none: more waits to be added than memory allows
  renewing --> building: the same
  renewing --> none: the database failed, and the old one weighs far too much
  building --> gone: hits were changed or deleted
  ready --> gone: the same
  renewing --> gone: the same
  gone --> [*]
```

`gone` is final: the site gets a new slot, which starts at `none`. A build of the old one stops, and nothing it read is used. After a page was deleted or merged, the new slot is `building` at once; after hits were deleted by age, imported or restored, at the next view, or by `-keep-days` itself.

An index is stale once a hit came too late to fit in. Then it no longer answers, and SQL does until the new one is `ready`.

On a site with up to 200,000 hits, a view waits for `building` to end. Once a `ready` index has added many days, or more hits or texts than it has room for, the next view builds a new one; the old one still answers while `renewing`. A job, `keepReady`, does the same every ten minutes without a viewer: it adds new hits, and builds an index that is stale, too large or missing. Without it, hits would wait for days and then be too old to fit in.

Deleting or merging a page drops only the index of its site, also one that is `building`, and starts a new one at once. A page without visits changes nothing.

### Mail: `mailState` in `internal/app/mail.go`

One per site, for the weekly report and for alerts. The database keeps when each was last sent, so a restart changes nothing.

```mermaid
stateDiagram-v2
  [*] --> waiting
  waiting --> due: Monday at eight, or a rush of visitors
  due --> sent: the mail server took it
  due --> due: an error, tried again an hour later
  sent --> waiting: the next week, or 12 hours after an alert
```

A week without a server is not lost: its report is `due` until the next Monday.

### Google: `SearchConsole` in `internal/app/search.go`

```mermaid
stateDiagram-v2
  [*] --> signedOut
  signedOut --> signedIn: signIn, before a question
  signedIn --> signedOut: the token expired, or Google refused it
```

After an early refusal, GoCounter signs in and asks once more. If Google refuses a property, GoCounter forgets the list of properties and reads it again with the next question.

### Search Console key: `searchSource` in `internal/app/search.go`

Where the key comes from. The settings page shows the same three states.

```mermaid
stateDiagram-v2
  [*] --> none
  [*] --> stored: a key in the database
  [*] --> flag: -search-console
  none --> stored: the owner gives the password and a key Google accepts
  stored --> stored: the owner replaces it
  stored --> none: the owner removes it
```

In `flag`, Settings cannot change the key, and the server answers 409.

### Passkey questions: `ceremonies` in `internal/app/passkeys.go`

Each question to a passkey, from the server's question to the browser's answer, at most five minutes. There are two kinds, and only an answer of the same kind counts.

Only the owner can add a passkey. The server keeps those questions:

```mermaid
stateDiagram-v2
  [*] --> open: the server asks
  open --> [*]: answered in time
  open --> [*]: too late (refused)
  open --> [*]: five minutes passed (dropped with the next question)
```

At most 20 of them are open at once; one more drops the oldest.

Anyone can ask to sign in, and could push the owner's question out of a list. So the server keeps nothing of these: the question itself says when it ends, and carries a tag that only this server can make, for one address. The server only remembers which questions signed in:

```mermaid
stateDiagram-v2
  [*] --> asked: the server asks
  asked --> used: the right answer in time
  asked --> asked: a wrong answer (refused)
  asked --> [*]: five minutes passed
  used --> used: the same answer again (refused)
  used --> [*]: five minutes passed (dropped with the next sign-in)
```

A restart ends all questions of both kinds.

### Single steps

- An import replaces the earlier one from the same time in one transaction: either all rows change or none.
- Restoring an export, deleting a page and merging one are each a single transaction too.
- A hit is a `view`, an `event`, an `engage` or a `speed` (`hitKind` in `internal/app/ingest.go`).
- A goal is reached by an `event` or a `page` (`goalKind` in `internal/app/goals.go`).
