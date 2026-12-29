# GoCounter guide

## Run

To build GoCounter, you need Go 1.27 and a C compiler. The built dashboard is in `internal/app/web`, so you need Node only to change it.

```bash
go build ./cmd/gocounter
```

```bash
GOCOUNTER_PASSWORD='choose one' ./gocounter serve -sites example.com,blog.example.org
```

The dashboard is at http://127.0.0.1:8080. Put a proxy with HTTPS in front, and tell GoCounter which header carries the visitor's address: `-ip-header X-Forwarded-For` for Caddy or nginx, `-ip-header CF-Connecting-IP` behind Cloudflare. Without the right header, all visitors look like one. If the proxy runs at a cloud provider such as AWS or Hetzner, none of them is counted at all, and the log says so.

The proxy must also pass on the `Host` header and say with `X-Forwarded-Proto` that the visitor came by HTTPS. Caddy does both; nginx needs `proxy_set_header Host $host;` and `proxy_set_header X-Forwarded-Proto $scheme;`. GoCounter needs them to tell the dashboard's own requests from those of other sites, for passkeys, and to keep the sign-in cookie to HTTPS.

Without `GOCOUNTER_PASSWORD`, GoCounter makes up a password for this run and prints it. Codes and passkeys stay as they are.

GoCounter listens on `127.0.0.1:8080` and keeps its data in `gocounter.duckdb` in the folder you start it from. `-listen` or `GOCOUNTER_LISTEN` changes the first, `-db` the second. `gocounter serve -h` and `gocounter import -h` list every flag.

Only the user who runs GoCounter can read a database it makes. Version 0.4.1 and older left that to the system, so if other people have an account on the machine, stop GoCounter, run `chmod 600 gocounter.duckdb` and start it again. The log warns you as long as others can read the database. On Windows, the database has the permissions of its folder, so choose one that others cannot read.

For countries, pass a location database in MaxMind's format: `-geoip country.mmdb`. A city database also gives regions, which the dashboard lists once you filter by a country.

### With Docker

The image is `ghcr.io/philippdubach/gocounter`, for Intel, AMD and ARM processors. [compose.yaml](../compose.yaml) is a start: put your sites in it, then run:

```bash
GOCOUNTER_PASSWORD='choose one' docker compose up -d
```

The image `ghcr.io/philippdubach/gocounter` follows the newest code. To stay on one release, name it, as in `ghcr.io/philippdubach/gocounter:0.4.10`, or `:0.4` for its fixes too. `gocounter version` and the end of Settings say which one runs.

Flags go after `serve`, as without Docker. The database is in the volume at `/data`. GoCounter runs as user 65532, so if you mount a folder of your own there, let that user write to it. Give other files, such as a location database, a mount too: `-v ./country.mmdb:/country.mmdb:ro`, then `-geoip /country.mmdb`.

To import, stop the server first:

```bash
docker run --rm -v gocounter_data:/data -v ./access.log:/access.log:ro ghcr.io/philippdubach/gocounter import -site example.com /access.log
```

If your volume has another name, `docker volume ls` shows it.

## Add to a site

```html
<script defer src="https://stats.example.com/script.js" data-site="example.com"></script>
```

- Single-page apps need nothing extra.
- A page with a canonical link on the same site counts under that address.
- `/about` and `/about/` are one page, shown as `/about`.
- The script leaves out query parameters, because they can hold private data. If some of them make a different page, name them: `data-params="id,page"`. The list applies to canonical links too.
- Count an event with `<button data-gocounter-event="signup">` or `gocounter('signup')`. An event can have one detail, such as which plan: `data-gocounter-detail="yearly"` or `gocounter('signup', 'yearly')`. To see the details, click the event in the dashboard.
- Let the script count clicks by itself: `data-track="links,downloads,forms"`, or only some of them. They appear as the events "Outbound link", "Download" and "Form". Addresses come without their query parameters. For a form, the script sends only its name (or id, or the page it is on), never what someone typed.
- Change what a page is called, or leave it out, with a function that is there before the script loads:

  ```html
  <script>
    gocounterPage = ({ path, title }) => {
      if (path.startsWith('/drafts/')) return false // Not counted.
      return { path: path.toLowerCase(), title } // What you leave out stays as it is.
    }
  </script>
  ```

  On a page for missing addresses, `gocounterPage = () => ({ path: '/404' })` puts them all together.
- Say more about a page, such as its author or topic: see [Custom fields](#custom-fields).
- Leave yourself out: in Settings, under "Leave yourself out", open the link for each site once in every browser you use, or add your address. The link opens your site with `#gocounter-skip=<token>`, and the script asks the server to check that site's token before it counts nothing in that browser; `#gocounter-count=<token>` counts it again. A bare `#gocounter-skip` or a guessed token does nothing. Private windows forget this, and Safari does after seven days without a visit. For IPv6, "Leave it out" adds the whole /64 network, because devices change the rest of their address every day. Settings can hold up to 100 addresses. A new one is left out at once, and `-ignore-ip` still works beside them. Neither changes visits counted before.
- To serve a copy of the script from your own site, for example with an integrity hash, say where it sends to: `data-endpoint="https://stats.example.com/api/event"`. The script checks skip links at the same address with `/api/skip` in place of `/api/event`, so a proxy that passes only some paths must pass both. After an update of GoCounter, update the copy too.
- `data-omit="reading,speed"` stops the script from measuring reading time, page speed or both. The server's `-omit` only throws away what arrives.
- The script ignores local addresses unless its tag has `data-allow-local`.
- `data-wait="person"` counts a view only when the reader first moves the pointer, touches the screen, presses a key or scrolls. Bots that load pages without input are left out, and readers who leave without doing anything too. Until then the script sends nothing. Load the script with the page as usual: a site that adds the script only after the first input loses the readers who leave while it loads.

GoCounter does not count bots, browsers that a program drives (the script sends nothing from them), visits from the addresses of cloud providers such as AWS, Azure or Hetzner, or visits sent by the sites in `internal/app/spammers.txt`, a [public list](https://github.com/matomo-org/referrer-spam-list) of sites that send fake visits. To update the list, replace the file and build again. Programs run at cloud providers, but some VPNs do too, and their users are not counted either. Safari's iCloud Private Relay is not among them. The same holds for log files, but not for what your own server sends to `/api/hits`: that counts whatever the address.

### Custom fields

Say what you like about a page or its reader, and the dashboard shows visitors, reading time and goals for each value:

```html
<script defer src="https://stats.example.com/script.js" data-site="example.com"
  data-field-author="Ann Meier" data-field-topic="Maps|Data"></script>
```

- `|` separates several values. The visitor then counts for each of them.
- Click a value to see only those visits. Events on the page have its fields too, so you can see which author's readers sign up.
- In a single-page app, or if JavaScript knows the value, use `gocounterPage`, which adds to the fields of the script tag:

  ```html
  <script>
    gocounterPage = () => ({ fields: { topic: ['Maps', 'Data'], member: isSignedIn() ? 'yes' : 'no' } })
  </script>
  ```

- A page can have up to 20 values, and the dashboard shows the 12 fields with the most visitors. Fields count only from the time you add them.
- Don't send names, email addresses or customer numbers of your readers. GoCounter stores fields as they are, and guests of a public site see them.

## Count without the script

**A picture**, for readers without JavaScript. It cannot measure reading time. `path` is required; `title`, `ref`, `source`, `campaign` and fields, such as `field.author=Ann`, are optional. Inside `noscript`, nobody counts twice:

```html
<noscript><img src="https://stats.example.com/pixel.gif?site=example.com&path=/about" referrerpolicy="origin" alt=""></noscript>
```

GoCounter counts the picture only if the browser says that your site shows it. Browsers do, unless the site has a `Referrer-Policy` that forbids it; `referrerpolicy="origin"` makes an exception for this picture. Without an address, GoCounter does not count it, even if the page is on another host of the same domain.

**From your server**, with a key of at least 16 characters in `GOCOUNTER_API_KEY`:

```bash
curl https://stats.example.com/api/hits \
  -H "Authorization: Bearer $GOCOUNTER_API_KEY" \
  -d '{"site": "example.com", "hits": [{"path": "/buy", "event": "paid", "ip": "192.0.2.7", "userAgent": "Mozilla/5.0 …"}]}'
```

Send up to 1000 hits per request; if one is wrong, GoCounter counts none. Each needs a `path`. Optional are `title`, `event` (without it, the hit is a page view), `detail` of the event, `ref`, `source`, `campaign`, `fields` (such as `{"author": "Ann"}`), `language`, `width` and `time` (such as `2026-12-15T10:00:00Z`). To tell visitors apart, send `ip` and `userAgent`, which also joins the hit to what the script counted that day, or a `visitor` id of your own. With none of them, every hit is a new visitor.

**From log files** of nginx and Apache (common and combined format) or Caddy (JSON), also gzipped. Stop the server, then:

```bash
./gocounter import -site example.com access.log
```

This counts pages that were delivered, not files, errors or bots. Lines longer than 1 MB are left out and named in the result. GoCounter saves 100,000 views at a time, so if an import stops early, run it again. You can import overlapping files or the same one again: GoCounter skips lines it added before. Add `-params id` if a query parameter makes a different page, and the same `-geoip`, `-omit` and `-ignore-ip` as for `serve`. Visits that the script also counted count twice.

## Choose what to collect

- `-omit country,language` leaves things out for good. It knows `visitor`, `referrer`, `country`, `region`, `language`, `browser`, `system`, `device`, `reading` and `speed`. Without `visitor`, every view counts as a visitor of its own.
- `-ignore-ip 192.0.2.7,2001:db8:1:2::/64` does not count these addresses and networks. For IPv6, use the network (`/64`), because the rest of the address changes. The addresses saved in Settings are left out too.
- `-keep-days 400` deletes older hits of all sites, imported ones too, when the server starts and every hour. Only an export brings them back. To compare with the year before, keep at least 730 days.
- `-max-gb 5` stops counting once the database holds 5 GB. Anyone can send hits, so without a limit a stranger could fill the disk. GoCounter also stops when the disk has less than 200 MB left. It can tell that on Linux, macOS and Windows; anywhere else, it starts only with `-max-gb`. The log says when it stops and when it goes on. Deleting hits makes room again. `-max-gb` holds only for the server: an import can go past it, and the server then counts nothing until you delete hits or raise the limit.

## Choose how the dashboard looks

Settings, in the menu at the top right, is a page of its own. Every choice there saves at once. Choose the period that the dashboard opens with: today, the last 24 hours, 7, 30 or 90 days, or 12 months. It starts as 30 days, and holds for all sites, on every device and for guests of public sites. A link or bookmark with a period of its own keeps that one.

There you also pick one of eight colour themes. Classic has the colours and font of GoatCounter. Light or dark stays a choice of each device, in the menu. You also choose whether the chart is a line or bars, whether the bars touch or have gaps between them, which column the lists show beside the visitors on a phone, whether the list of pages is sorted by views (the default) or by visitors, and whether the dashboard begins with the summary in words. Without it, filters and the title of an open page still show. "Order of the dashboard" moves the parts below the summary up and down, and the eye beside each part hides it from the dashboard or shows it again.

From anywhere, the site's name at the top left leads back to the view the dashboard opens with, without filters.

Search and filter, at the top or with ⌘K or Ctrl+K, finds the pages, sources, countries and other values of the period, and filters the dashboard by the one you choose. Every word you type has to be there, in any order, and case and accents don't count. Names that begin with what you typed come first, then words that begin with it, then text inside a word. The last choice, Pages containing, keeps every page whose address and title have all the words.

The dashboard speaks English (American or British), German, Spanish, French, Brazilian Portuguese, Indonesian and simplified Chinese. It follows the browser's language until you pick another under Language in the menu; each device keeps its own choice. Dates and numbers follow the language too. Messages from the server, such as a wrong password, stay in English.

"Today" begins at midnight. "Last 24 hours" is the hour in progress and the 23 before it; a visitor who was there before and after midnight counts twice in it, because visitors are counted by day.

## Sign in with codes or passkeys

A password alone can leak. Under "Sign-in" on the Settings page, add one or both of these. Each change asks for the password.

- **Authenticator codes:** scan the QR code with an app such as 1Password, Google Authenticator or Aegis. From then on the password also needs the six digits that the app shows. You also get eight recovery codes, each of which works once in place of a code, for when you lose your phone.
- **Passkeys:** sign in with a fingerprint, a face or a device PIN, without password or code. A passkey works only at the address where you added it, so add another one if your address changes. Passkeys need HTTPS, or `localhost` on your own computer: through an SSH tunnel, open http://localhost:8080 instead of http://127.0.0.1:8080.

A passkey does not switch the password off. Turn on codes too, so that a leaked password is not enough.

GoCounter allows few passwords a minute, for all strangers together. A browser that signed in before has tries of its own, so someone who guesses cannot lock you out: it keeps a second cookie, `gocounter-known`, for 400 days, which signs nobody in. On a new device while someone guesses, use a passkey.

Turning on codes, making new recovery codes and removing a passkey sign out your other devices. Turning on codes keeps the passkeys you have, so look through the list and remove any you don't know. Signing out ends all your sessions, so a copied sign-in cookie stops working. All of these also end the links under "Leave yourself out"; Settings then shows new ones. Browsers that are left out already stay so. None of these change the key in `GOCOUNTER_API_KEY`.

Changing `GOCOUNTER_PASSWORD` signs out every device and clears whatever someone with the old password could have added or copied: codes, passkeys, the links and the saved addresses under "Leave yourself out", and a Search Console key from Settings. Add them again afterwards. Browsers that are left out already stay so. GoCounter notices the change because the database keeps a slow hash of the password. A database from version 0.1 has none yet: start the new version with the old password first, or run `reset-signin` too.

If you cannot sign in any more, stop the server and run this. It clears the same things and ends all sessions; the password stays:

```bash
./gocounter reset-signin -db gocounter.duckdb
```

The secret of the app is in the database, so keep copies of that file as safe as the password.

## Goals, notes and comparisons

- To add a goal, choose Add goal under Goals and name an event or a page, such as `/thank-you` or `subscribe*`, where `*` stands for anything. A goal covers the past too. Every list then shows how many of its visitors reached the goal; click another goal to switch. Each site can have up to 20.
- Notes mark a day in the chart, such as "Moved to a new host". Guests of a public site don't see them.
- The arrows beside the period in the top bar show the same number of days just before or after it: from today to yesterday, or from the last 7 days to the 7 days before. The step forward stops at today. The last 24 hours have no arrows, because they are counted by the hour. A single hour steps to the hour before or after, up to the hour in progress.
- Click a bar or point of the chart to show only that hour, day, week or month in the rest of the dashboard. The other bars fade, and the chart, the summary and the numbers above it keep the whole period. A line under the chart names the time shown; click the same bar again, or the X in that line, to show the whole period. The browser's back button works too. A week or month at the edge of the period keeps only its days inside the period. On a touch screen one tap does the same. In the table under the chart, click the hour, day, week or month at the start of a row. On the keyboard, the arrow keys, Home and End move along the chart and Enter chooses.
- "First days", next to Pages, shows how many visitors up to five posts had gathered after the same number of days. It begins with the newest posts.
- Click a page in the list of pages to see a small chart of its visitors and where they came from. "Show only this page" below that shows the dashboard for the page alone.
- Click a source in the list of sources to see a small chart of its visitors and which pages they read. "Show only this source" shows the dashboard for those visitors alone.
- The dashboard of one page shows how far people read: the share of readers who reached each part of it.

Goals and notes are in the database but not in the CSV export.

## Search terms

Google tells only the owner of a site what people searched for. To see it in the dashboard:

1. In the [Google Cloud console](https://console.cloud.google.com), create a project, turn on the "Google Search Console API" and the "Google Site Verification API", create a service account, and download a key for it (JSON).
2. In GoCounter, open Settings, then Search terms, and add the key file. GoCounter checks the key with Google and says which of your sites the account may read.
3. For each site it may not read yet, click "Verify with a DNS record". GoCounter shows a TXT record; add it where the site's DNS is managed, then click "Check". A new record can take a few minutes, sometimes an hour, before Google sees it.

Search Console's own way, Settings, then Users and permissions, then Add user with restricted access, also works when Google accepts the account. Since 2026 it often refuses new service accounts with "email not found", which is a fault at Google; the DNS record avoids it.

The DNS record makes the account a verified owner of the domain. That is more than reading: whoever has the key could also manage users of the site in Search Console. GoCounter only reads. Keep the record, because Google checks it again now and then; to take the ownership back, delete the record or remove the account under Settings, then Ownership verification, in Search Console.

The key stays in the database until you remove it or change the password, so keep backups as safe as a password. Instead of Settings, you can start the server with `-search-console key.json`; the key then comes from that file, and Settings shows it without a way to change it.

GoCounter asks Google when you look, and stores no answers. Google learns which days, page and country you looked at, and nothing about your visitors. Its numbers are two to three days behind, so a period shorter than a week that ends now, such as today, shows Google's latest seven days instead. The panel says which. Click a term to see which of your pages Google listed for it, and one of those pages to see its dashboard. The numbers leave out rare searches, and follow only the filters for page and country. Guests don't see them.

## Mail

```bash
GOCOUNTER_SMTP='smtp://user:password@mail.example.com:587' ./gocounter serve -sites example.com \
  -mail-to you@example.com -mail-link https://stats.example.com -mail-tz Europe/Zurich
```

- Each site gets a weekly report on Monday after 8:00, or later if the server was off. The first one arrives as soon as you turn mail on.
- An alert comes when a site had at least 20 visitors within an hour and five times as many as usual at that time of day, at most every twelve hours.

`-mail weekly` or `-mail alerts` sends only one of them. `-mail-from` sets the sender. For port 465, write `smtps://`. The mail server must offer encryption, or GoCounter sends nothing and the log says so; only a server on the same machine may do without. If the password has characters such as `@` or `/`, write them percent-encoded.

## Show statistics to everyone

Add `-public example.com` to let anyone read that site's dashboard without signing in. They can filter but not export or change anything, and they don't see the names of your other sites. Filters can narrow a small site down to a single visit, so take care with sites that have few visitors.

## Show a visitor counter

Start the server with `-counter example.com`, then show on a page how many visitors it had:

```html
<img src="https://stats.example.com/counter.svg?site=example.com&path=/about" alt="">
```

Without `path`, the number is for the whole site. For your own words and style, get it as JSON:

```html
<span id="visitors"></span>
<script>
  fetch('https://stats.example.com/counter.json?site=example.com&path=' + encodeURIComponent(location.pathname))
    .then(r => r.json())
    .then(n => { document.getElementById('visitors').textContent = n.visitors.toLocaleString() + ' readers' })
</script>
```

The answer has `visitors` and `views`, both since GoCounter began to count, and is up to a minute old. Anyone can ask for the numbers of any page of that site. Sites in `-public` have a counter too.

## Delete or merge pages

Click a page in the dashboard, choose "Show only this page", then open the menu next to its title. Merging moves all its visits to another address, for example after you renamed the page. Both change the whole history, not only the period shown, and you cannot undo them, so export first.

## Import from GoatCounter

GoatCounter has two exports:

- **JSON** (a zip file) has your whole history, as totals. Use this one first.
- **CSV** has every single visit, but only from the time "Individual pageviews" was on in GoatCounter's settings. It is off by default. GoatCounter 2.7 and older only have this one.

Stop GoCounter, then run:

```bash
./gocounter import -site example.com goatcounter-export.zip
```

If you also have a CSV, import it afterwards. It takes the place of the totals from the same time:

```bash
./gocounter import -site example.com goatcounter-export.csv.gz
```

GoCounter refuses a file with more than a million visits of one page on one day, because each becomes a row of its own.

You can import a file again, or a history in several parts: each file replaces only what an earlier import added for the same time. The import leaves out hits from after GoCounter itself began to count, so you can run both for a while; `-overlap` imports them too. If your browser unpacked the zip file, give the folder. If you use `-keep-days`, the server deletes older hits again when it starts.

What is different about imported hits:

- From JSON, someone who reads three pages counts as three visitors, as in GoatCounter. Visitors therefore drop where GoCounter's own count begins. Bounce rate and entry pages are unknown.
- From JSON, the numbers for each page, browser, country and so on are exact, but GoatCounter does not say which belong together. If you filter by two of them, such as Firefox and Germany, the result is an estimate.
- From CSV, languages are missing.
- From both, reading times, page speed, fields and the names in `utm_campaign` are missing; `utm_source` is there as the source.

## What the numbers mean

- **Visitors**: distinct people per day. Someone who returns the next day counts again, because the key behind visitor ids changes daily (at midnight UTC) and GoCounter throws the old one away.
- **Change**: the percentage beside visitors or views, and "was" beside other numbers, compare with the same length of time just before. Today until now compares with yesterday until the same time. The last 7 days compare with the 7 days before, which also end at the current time of day. A tooltip on each number above the chart names the period.
- **Reading time**: seconds the page was visible, not counting time after a minute without input. The dashboard shows the median.
- **Finished**: 90% of the article was on screen and the reader stayed at least 10 seconds. The script measures the page's only `<article>`, or the whole page if there are none or several.
- **Goal**: visitors who reached it, each counted once a day. The share beside a source or page means those of its visitors who reached the goal the same day. If someone returns on another day to sign up, GoCounter cannot connect the two visits.
- **Channel**: sources in groups, such as Search, Social, Newsletters and AI assistants. The list is in `internal/app/channels.go`. Many apps and some assistants don't say where a click came from; those visits are under "Direct or unknown".
- **Page speed**: three of four views were this fast or faster. "Slowest pages" lists up to four pages whose main content appears later than Google calls good, with the number of views measured. A page needs at least 10 of them in the period, because with fewer, one slow visitor decides. The green, yellow and red marks follow Google's limits. "Everything has loaded" is the time until the last picture and script were there; Google has no limit for it, and readers who left earlier are not in it. Browsers differ in what they measure, and only the first page of a visit is measured. Pages opened in a background tab are left out. Safari doesn't always say that a tab was hidden, so there the script leaves out the largest part when it appears more than a minute after the page loaded.
- **Busiest times**: views in an average week, in your browser's time zone.
- **Source**: how the visit began. A filter on "Hacker News" includes every page those visitors read that day.

GoCounter uses IP addresses and full user agents to make the visitor id, and does not store them. Of version numbers, it keeps only the first part for browsers and the first two parts for systems.

## Speed and memory

GoCounter keeps each site's newest hits in memory too, five million across all sites. A view of 30 days takes about 18 ms on a laptop if the site has four million hits, and 2 ms if it has 60,000.

On Linux, the program uses about 75 MB with 60,000 hits, 180 MB with a million and 530 MB with five million, not counting the program file. While it reads the hits, at the start and now and then later, it needs more for a moment: up to 190 MB, 700 MB and 1.5 GB.

Anyone can send hits with new addresses, titles and fields, so their texts have a limit too: 128 MB in memory, where a blog with five million hits has less than 1 MB. Beyond that, GoCounter keeps fewer hits of the site in memory, and the log says so. Of the hits of today and yesterday, which take more memory, it keeps at most 1.25 million. For a site with many different texts, the dashboard answers one view after another, and with fewer processors at once.

After a start, GoCounter needs a moment to read a large site into memory (four million hits: about 2 seconds on a laptop). Until then, and for hits older than the newest five million, the database answers, which takes up to a second.

## Back up

Stop the server, copy `gocounter.duckdb`, and start it again. Don't copy it while the server runs: the copy may be broken. Or use Export CSV in the dashboard, which saves one site. To restore it, stop the server and run:

```bash
./gocounter import -site example.com example.com.csv
```

Hits from before or after the time in the file stay. If the database already has hits from that time, nothing changes unless you add `-replace`.

In the file, an event does not say which view it belongs to. On a page left open past midnight, that would join the visitor's two days.

## Change the dashboard

The dashboard is a React app in `ui`, made with [shadcn/ui](https://ui.shadcn.com) (Base UI and Tailwind CSS). The tracking script is `ui/public/script.js`. Build both into `internal/app/web`, then rebuild the program:

```bash
npm --prefix ui ci
```

```bash
npm --prefix ui run build && go build ./cmd/gocounter
```

Never edit `internal/app/web` by hand; each build replaces it. For live reload, start GoCounter on port 8080 and run `npm --prefix ui run dev`. Add components with `npx shadcn@latest add <name>` inside `ui`.

## The demo

[gocounter.philippd.workers.dev](https://gocounter.philippd.workers.dev) runs the dashboard of the latest release without a server. `cmd/gocounter-demo`, built with `-tags demo`, makes 400 days of visits to a blog that does not exist, asks the real handlers for every view the dashboard can show, and saves each answer as a file. The demo build of the dashboard reads those files instead of asking a server. It keeps the look of the dashboard in the browser and refuses every other change. It knows the presets, three steps back with the arrows, the last 90 days one by one, the hours of the last 30 days, the weeks and months in the presets, and one filter at a time.

To try it on your computer:

```bash
npm --prefix ui run build:demo && go run -tags demo ./cmd/gocounter-demo demo/dist/demo
```

```bash
python3 -m http.server -d demo/dist 8101
```

`.github/workflows/demo.yml` builds and deploys it each hour, so the visits reach the current hour, and for each new tag. One job builds it without any secret, and a second one, which installs only the deploy tool, has the Cloudflare token.

## Translate the dashboard

Every text of the dashboard goes through `t()` in `ui/src/lib/i18n.ts`, and each language has a file in `ui/src/locales`. `npm --prefix ui run messages` lists all messages in `ui/i18n/messages.json`, each with its English text and a note on where it stands. `ui/i18n/glossary` holds the words each language uses for visitors, views and the like. After a change of text, run that command and add the new messages to every language.

Translations into more languages are welcome. To add one:

1. Add the language to `languages` in `ui/src/lib/i18n.ts`: its code, its name in that language, and `rtl: true` if it reads from right to left.
2. Copy `ui/src/locales/en-US.json` to `ui/src/locales/<code>.json` and translate every message. Keep the names in braces, the tags such as `<strong>` and the `#` as they are, and give plurals the forms your language needs.
3. Write `ui/i18n/glossary/<code>.md` with your words for the main terms, so that later texts use the same ones.
4. Run `npm --prefix ui test`; it names any message that is missing or lost a value. Then build, pick the language in the menu and read through the dashboard.
5. Open a pull request on [GitHub](https://github.com/philippdubach/gocounter). Corrections to an existing language are welcome the same way.

## Test

```bash
go test -race -tags demo ./...
```

```bash
npm --prefix ui test
```

```bash
npm --prefix ui run lint
```

[state-machines.md](state-machines.md) lists every state the program can be in and what moves it on.
