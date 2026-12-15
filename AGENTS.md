# Working on GoCounter

Web analytics in one Go program with a DuckDB file. The README says how to run it and what the numbers mean.

## Where things are

| Path | What it does |
|---|---|
| `main.go` | Commands, server start and stop, routes |
| `store.go` | Database, batched writes |
| `ingest.go` | Takes hits from the tracking script |
| `stats.go` | Queries behind the dashboard |
| `import.go` | GoatCounter import |
| `auth.go`, `static.go` | Sign-in; files in `web` |
| `ui/src/machines` | Dashboard states, without React |
| `ui/src/lib` | Requests, address bar, and the hooks that run the machines |
| `ui/src/components` | What is drawn; `components/ui` comes from shadcn |
| `ui/public/script.js` | Tracking script |
| `web` | Build output. Never edit it |

## Check a change

Run all three. After a change in `ui`, build again before `go build`, because the program embeds `web`.

```bash
go vet ./... && go test -race ./...
```

```bash
npm --prefix ui test && npm --prefix ui run lint
```

```bash
npm --prefix ui run build && go build
```

For speed, compare before and after. The first dashboard run makes five million hits; `BENCH_HITS` sets fewer, and `BENCH_DB` keeps the file for the next run.

```bash
go test -run xxx -bench . -benchtime 2s .
```

## States

Read `docs/state-machines.md` before changing how something loads, fails, opens or closes.

- Give a thing with more than two situations one `state` field, not several booleans. Data that exists only in one state belongs to that state's type.
- Transitions with rules go into a function in `ui/src/machines`: no React, no requests, no clock, and a test in `ui/test/machines.test.ts`. A choice without rules can be a `useState` with named values.
- Use a `switch` without `default`, so the type checker names every place a new state is missing.
- Elements carry the state as `data-state`. In a browser test, wait for `main[data-state="shown"]` instead of a fixed time.
- Update the diagram with the code.

## Other rules

- In `stats.go`, keep text out of temporary tables. DuckDB stores it compressed, and unpacking it made the dashboard three times slower. Copy hashes and look the text up at the end.
- `script.js` runs on other people's pages: no dependencies, nothing stored, no errors thrown, and small.
- The server answers a hit only after it is on disk. Keep it that way, and never add a wait to collect a batch: hits that arrive during one commit share the next.
- The program is called GoCounter in text and `gocounter` in commands and code.
