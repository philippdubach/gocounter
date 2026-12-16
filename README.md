# GoCounter

A modern, privacy-friendly rebuild of [GoatCounter](https://github.com/arp242/goatcounter) in Go. It shows what visitors read, whether they finished, and where they came from.

- No cookies. IP addresses and full user agents are never stored, and visitor ids change every day.
- You host it yourself: one program and one [DuckDB](https://duckdb.org) file.
- It counts page views, reading time, events, goals and page speed.
- It imports your GoatCounter history.

## Run

You need Go 1.27 and a C compiler.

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
