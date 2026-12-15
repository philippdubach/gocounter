# GoCounter

Self-hosted web analytics for people who write: what visitors read, whether they finished, and where they came from. One program, one database file, no cookies.

## Run

Needs Go 1.27 and a C compiler to build. The built dashboard is in `web`, so Node is only needed to change it.

```bash
go build
```

```bash
GOCOUNTER_PASSWORD='choose one' ./gocounter serve -sites example.com,blog.example.org
```

The dashboard is at http://127.0.0.1:8080. Put a proxy with HTTPS in front, and tell GoCounter which header carries the visitor's address: `-ip-header X-Forwarded-For` for Caddy or nginx, `-ip-header CF-Connecting-IP` behind Cloudflare. Without the right header, all visitors look like one.

For countries, pass a MaxMind-format country database: `-geoip country.mmdb`.

## Add to a site

```html
<script defer src="https://stats.example.com/script.js" data-site="example.com"></script>
```

- Single-page apps need nothing extra.
- Count an event with `<button data-gocounter-event="signup">` or `gocounter('signup')`.
- Leave yourself out: run `localStorage.setItem('gocounter-skip', '1')` in the browser console on your site.
- Local addresses are ignored unless the script tag has `data-allow-local`.

## Import from GoatCounter

Export a CSV in GoatCounter, stop GoCounter, then run:

```bash
./gocounter import -site example.com export.csv.gz
```

A second import replaces the first. GoatCounter has no reading times, so those stay empty for imported visits. If both tools ran at the same time, that period counts twice.

## What the numbers mean

- **Visitors**: distinct people per day. Someone who returns the next day counts again, because the key behind visitor ids changes daily (at midnight UTC) and the old one is discarded.
- **Reading time**: seconds the page was visible, not counting time after a minute without input. The dashboard shows the median.
- **Finished**: 90% of the article was on screen and the reader stayed at least 10 seconds. The script measures the page's only `<article>`, or the whole page if there are none or several.
- **Source**: how the visit began. A filter on "Hacker News" includes every page those visitors read that day.

IP addresses and full user agents are used to make the visitor id and are not stored.

## Back up

Stop the server and copy `gocounter.duckdb`, or use Export CSV in the dashboard.

## Change the dashboard

The dashboard is a React app in `ui`, made with [shadcn/ui](https://ui.shadcn.com) (Base UI and Tailwind CSS). The tracking script is `ui/public/script.js`. Build both into `web`, then rebuild the program:

```bash
npm --prefix ui ci
```

```bash
npm --prefix ui run build && go build
```

Never edit `web` by hand; each build replaces it. For live reload, start GoCounter on port 8080 and run `npm --prefix ui run dev`. Add components with `npx shadcn@latest add <name>` inside `ui`.

## Test

```bash
go test -race ./...
```

```bash
npm --prefix ui test
```

```bash
npm --prefix ui run lint
```

[docs/state-machines.md](docs/state-machines.md) lists every state the program can be in and what moves it on.
