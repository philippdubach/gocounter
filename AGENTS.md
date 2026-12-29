# Working on GoCounter

Web analytics in one Go program with a DuckDB file. `docs/guide.md` says how to run it and what the numbers mean; the README is only a short introduction.

## Where things are

`cmd/gocounter/main.go` only starts the program and holds the version that the Docker build sets. The rest of the Go code is one package in `internal/app`, except `internal/duckdb`, which names the parts of DuckDB that the Docker image has:

| File | What it does |
|---|---|
| `main.go` | Commands, server start and stop, routes |
| `store.go` | Database, batched writes |
| `space.go`, `space_unix.go`, `space_windows.go`, `space_other.go` | When to stop counting because the disk or the database is full; who may read the database file |
| `ingest.go` | Turns hits into rows; takes those of the script |
| `api.go` | Tracking pixel, and the API for servers |
| `logs.go` | Log file import |
| `retention.go` | Deletes old hits |
| `stats.go` | The dashboard's numbers, by SQL |
| `index.go` | Hits in memory, kept up to date |
| `columns.go` | Reads whole columns from DuckDB, for the index and the export; the only use of `unsafe` |
| `scan.go` | The dashboard's numbers, from memory |
| `duckdb.go` | Links `internal/duckdb`; only with the image's build tag |
| `spread.go` | Medians and other quantiles of many numbers |
| `samples.go` | The numbers that a quantile needs, kept in small pieces |
| `kept.go` | Goals, notes, settings and region names in memory |
| `import.go` | Tells what kind of file an import is |
| `goatcounter.go` | Import of GoatCounter's CSV and JSON exports |
| `export.go` | CSV export, and restoring it |
| `channels.go` | Groups of sources |
| `goals.go` | Goals and notes |
| `fields.go` | Custom fields of a page, such as its author |
| `compare.go` | First days of several pages |
| `search.go` | Search terms from Google Search Console |
| `mail.go`, `mail.html` | Weekly report and alerts |
| `pages.go` | Deleting and merging pages |
| `public.go` | What guests may read |
| `counter.go` | Visitor counter to show on a site |
| `ignore.go` | Addresses that are not counted, saved in Settings |
| `spam.go` | Referrer spam; the list is `spammers.txt` |
| `auth.go`, `static.go` | Sign-in and sessions; files in `web` |
| `codes.go`, `passkeys.go` | Authenticator and recovery codes; passkeys |
| `version.go` | Which version runs |
| `demo.go` | Made-up visits and the answers for the demo; only with `-tags demo` |
| `testdata` | Files for the tests |
| `web` | The built dashboard, which the program embeds. Never edit it |

The dashboard is in `ui`:

| Path | What it does |
|---|---|
| `ui/src/machines` | Dashboard states, without React |
| `ui/src/lib` | Requests, address bar, and the hooks that run the machines |
| `ui/src/lib/parts.ts` | Parts of the page, their order, and those hidden |
| `ui/src/lib/i18n.ts`, `ui/src/locales` | Languages of the dashboard and their texts |
| `ui/src/themes.css`, `ui/src/lib/colors.ts` | Colour themes; their icons are in `ui/public/icons` |
| `ui/src/components` | What is drawn; `components/ui` comes from shadcn |
| `ui/src/components/plot.tsx`, `ui/src/lib/plot.ts` | The charts, and their geometry: axis numbers, labels, lines and bars |
| `ui/public/script.js` | Tracking script |
| `ui/src/demo.ts`, `ui/src/lib/demo-key.ts` | Answers the demo's requests from files |
| `ui/scripts/world.mjs` | Makes the map's outlines, `ui/src/assets/world.json` |

Everything else:

| Path | What it does |
|---|---|
| `docs/guide.md` | How to run GoCounter, and what the numbers mean |
| `docs/state-machines.md` | States of the dashboard and the server |
| `docs/threat-model.md` | What the code defends against, and where |
| `Dockerfile`, `compose.yaml` | Docker image; `.dockerignore` names every file it needs |
| `.github/workflows/image.yml` | Publishes the image from GitHub, the mirror of Forgejo |
| `cmd/gocounter-demo`, `demo` | The demo at gocounter.philippd.workers.dev, and its Cloudflare settings |
| `.github/workflows/demo.yml` | Deploys the demo each hour and for each tag |

## Check a change

Run all three. After a change in `ui`, build again before `go build`, because the program embeds `internal/app/web`.

```bash
go vet -tags demo ./... && go test -race -tags demo ./...
```

```bash
npm --prefix ui test && npm --prefix ui run lint
```

```bash
npm --prefix ui run build && go build ./cmd/gocounter
```

If a change may affect speed, run the benchmarks before and after it. The first dashboard run makes five million hits; `BENCH_HITS` sets fewer, and `BENCH_DB` keeps the file for the next run.

```bash
go test -run xxx -bench . -benchtime 2s ./internal/app
```

## States

Read `docs/state-machines.md` before changing how something loads, fails, opens or closes.

- Give a thing with more than two situations one `state` field, not several booleans. Data that exists only in one state belongs to that state's type.
- Transitions with rules go into a function in `ui/src/machines`: no React, no requests, no clock, and a test in `ui/test/machines.test.ts`. A choice without rules can be a `useState` with named values.
- Use a `switch` without `default`, so the type checker names every place a new state is missing.
- Elements carry the state as `data-state`. In a browser test, wait for `main[data-state="shown"]` instead of a fixed time, and after an edit for `main[data-refresh="resting"]`: until then, the numbers are those from before it.
- A counter such as `asked` that restarts a request belongs to the machine too, not beside it. What can be computed from a state, such as the settings on screen, is computed (`unsaved`), not kept a second time.
- In Go, a state is a string type with a constant for each value, such as `slotState`, and one place that changes it.
- Update the diagram with the code. A test fails if `docs/state-machines.md` lacks a state of a machine, in the dashboard or on the server. A new state type on the server goes into `TestStatesAreDocumented`.
- A panel with its own request uses `useAnswer` and `AnswerPanel`; a dialog that changes something uses `useEdit`. Both already handle loading, failing and trying again.

## Text and languages

The dashboard speaks seven languages, English in two forms: English (US and UK), German, Spanish, French, Portuguese (Brazil), Indonesian and Chinese (simplified).

- Every text a person sees or hears goes through `t()` from `ui/src/lib/i18n.ts`, with an `id`, the English `defaultMessage` and a `description` that tells a translator where it stands and what its values are.
- Give a sentence one message, with its values inside: `{visitors, plural, one {# visitor} other {# visitors}}`, and tags such as `<fact>…</fact>` for links. Never join pieces of sentences in code, because other languages order them differently.
- Format numbers, dates and durations with `Intl` and `locale` from `stats.ts`, never by hand.
- Use logical classes (`ms-2`, `ps-3`, `start-0`, `text-start`) instead of `ml-2`, `pl-3`, `left-0`, `text-left`, so that a language read from the right can be added.
- After a change of text, run `npm --prefix ui run messages` and add the new ids to every file in `ui/src/locales`. A test fails until all languages have them.
- Server messages from Go stay English.

## Other rules

- A new route needs `auth.Require`, unless guests of a public site may use it: then `readable`. Only the counter is open to every site in `-counter`. Add new routes to `TestPublicSite`.
- Whatever changes how to sign in goes through `Auth.change`, and asks for the password with `confirmed`.
- Every way to count goes through `Ingest.event`, so that `-omit` always holds. Addresses and user agents are used there and stored nowhere, not even as a hash that could be guessed.
- A new column in `events` goes at the end of the table, with an `alter table` for older databases. It also goes into `exportColumns`, and old exports must still restore.
- In `stats.go`, keep text out of temporary tables. DuckDB stores it compressed, and unpacking it made the dashboard three times slower. Copy hashes and look the text up at the end.
- The dashboard is counted twice: in `scan.go`, which is fast, and in `statsSQL`, which answers when the index cannot. A new number goes into both, and into `TestIndexAgrees`, which asks both at random.
- Whatever writes to `goals`, `notes`, `regions` or `meta` calls `kept.forget` afterwards.
- New hits are saved with `Append`. Whatever changes or deletes hits goes through `change`, which drops the indexes of all sites. If it is about one site only, it goes through `changeSite`, which adds the site to each statement and drops only that index.
- Hits come from strangers. Whatever keeps their texts or counts by them needs a limit in bytes or rows, in Go and in SQL, because DuckDB's memory limit does not cover the rows it answers with. `limits_test.go` tests the limits.
- A slow test begins with `t.Parallel()`, unless it changes a package variable or the umask, or measures time or memory. Those run alone, before the parallel ones.
- A text that outlives its request is copied (`strings.Clone`, or `Event.row`), or it keeps the whole request in memory.
- `Dockerfile` names its base images by digest, and `.github/workflows/image.yml` the BuildKit that builds them. Look up new digests before each release; the `Dockerfile` says how.
- The Docker image has only DuckDB's core, its usual functions and time zones, see `internal/duckdb/link.go`; `go build` alone links everything. A query that needs more, such as one that reads JSON or Parquet, works on your machine and fails in the image, unless you add the extension there. The tests in `image.yml` run with the image's parts.
- Every connection to DuckDB runs in UTC. Open the database only with `OpenStore`.
- `script.js` runs on other people's pages: no dependencies, no errors thrown, and small. It stores nothing, except `gocounter-skip` when someone opens the page with `#gocounter-skip=` and a token that the server knows. Any element with a `name` or an `id` can hide a property of `document` or `window`, so check the type of what you read from them. Do not format it with Prettier.
- The server answers a hit only after it is on disk. Keep it that way, and never add a wait to collect a batch: hits that arrive during one commit share the next.
- The demo answers only what `demoCrawl.all` in `demo.go` asked for. A new request of the dashboard goes there too, or the demo shows its message instead.
- The program is called GoCounter in text and `gocounter` in commands and code.
- A feature people would choose GoCounter for, such as a way to sign in or to change the dashboard, also goes into the short list at the top of `README.md`, and into `docs/guide.md`.
