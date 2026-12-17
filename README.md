![The GoCounter dashboard on a computer and, in dark mode, on a phone](docs/images/hero.png)

# GoCounter

A modern, privacy-friendly rebuild of [GoatCounter](https://github.com/arp242/goatcounter) in Go. It shows what visitors read, whether they finished, and where they came from.

- No cookies. IP addresses and full user agents are never stored, and visitor ids change every day.
- You host it yourself: one program and one [DuckDB](https://duckdb.org) file.
- It counts page views, reading time, events, goals and page speed, and compares authors, topics or any other field you add.
- It imports your GoatCounter history.

## Screenshots

Click a page to see where its readers came from and how far they got.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/article-dark.png">
  <img src="docs/images/article-light.png" alt="One article: visitors per day, and the share of readers who reached each part">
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
  ghcr.io/philippdubach/gocounter serve -sites example.com
```

Or build it yourself, with Go 1.27 and a C compiler:

```bash
git clone https://github.com/philippdubach/gocounter && cd gocounter && go build
```

```bash
GOCOUNTER_PASSWORD='choose one' ./gocounter serve -sites example.com
```

Open http://127.0.0.1:8080, then add the script to your site:

```html
<script defer src="https://stats.example.com/script.js" data-site="example.com"></script>
```

The [guide](docs/guide.md) covers HTTPS, countries, goals, mail reports, imports, backups and what each number means.

GoCounter is a separate project, not affiliated with GoatCounter.

## License

[MIT](LICENSE)
