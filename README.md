![The GoCounter dashboard on a computer and, in dark mode, on a phone](docs/images/hero.png)

# GoCounter

Privacy-aware open source web analytics platform [GoatCounter](https://github.com/arp242/goatcounter) rebuilt in Go. It shows what visitors read, whether they finished, and where they came from.

Try the [demo](https://gocounter.philippd.workers.dev). It shows made-up visits to a blog that does not exist, and keeps your settings in your browser.

- No cookies. GoCounter never stores IP addresses or full user agents, and visitor ids change every day.
- You host it yourself: one program and one [DuckDB](https://duckdb.org) file.
- It counts page views, reading time, events, goals and page speed, and compares authors, topics or any other field you add. It leaves out bots.
- Filter by any page, source or country, or click a bar of the chart to see only that hour or day.
- Sign-in can also ask for a code from an authenticator app, with recovery codes for a lost phone, or use a passkey instead of the password.
- You choose how the dashboard looks: eight colour themes, one of them GoatCounter's own, a line or bar chart, and the order of its parts and which of them show.
- The dashboard speaks English (American and British), German, Spanish, French, Brazilian Portuguese, Indonesian and simplified Chinese.
- With a key from Google, added in Settings, it shows what people searched for before they came.
- It can mail you a weekly report, and an alert when far more people visit than usual.
- You can open a site's dashboard to everyone, or show a visitor counter on your pages.
- Settings leave your own visits out, by browser or by address.
- It also counts without JavaScript, from your own server, and from log files of nginx, Apache and Caddy.
- It imports your GoatCounter history.

## Screenshots

Click a page to see where its readers came from and how far they got, or a source to see which pages its visitors read.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/article-dark.png">
  <img src="docs/images/article-light.png" alt="One article: views per day, and the share of readers who reached each part">
</picture>

The map shows where visitors live, and the grid when they read.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/when-where-dark.png">
  <img src="docs/images/when-where-light.png" alt="A world map of visitors, and views by weekday and hour">
</picture>

The numbers in the pictures are made up.

## Run

```bash
docker run -d --name gocounter -p 127.0.0.1:8080:8080 -v gocounter:/data -e GOCOUNTER_PASSWORD='choose one' \
  ghcr.io/philippdubach/gocounter:0.4 serve -sites example.com
```

Or build it yourself, with Go 1.27 and a C compiler:

```bash
git clone https://github.com/philippdubach/gocounter && cd gocounter && go build ./cmd/gocounter
```

```bash
GOCOUNTER_PASSWORD='choose one' ./gocounter serve -sites example.com
```

Open http://127.0.0.1:8080, then add the script to your site:

```html
<script defer src="https://stats.example.com/script.js" data-site="example.com"></script>
```

The [guide](docs/guide.md) covers HTTPS, codes and passkeys, countries, goals, mail reports, imports, backups and what each number means.

GoCounter is not affiliated with GoatCounter.

## Translations

The dashboard speaks seven languages. To add another or improve one, see [Translate the dashboard](docs/guide.md#translate-the-dashboard).

## License

[MIT](LICENSE)
