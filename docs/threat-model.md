# Threat model: GoCounter
<!-- threat-model-format: 1 -->

## System

GoCounter is a self-hosted, single-tenant web analytics server written in Go with a React dashboard and a small browser tracking script. It reads hits, stores them in one DuckDB file, and serves the dashboard over HTTP. The same binary provides an import command and `reset-signin`; tests, examples and some build files in the repository do not ship.

Deployment facts: the dashboard is normally reachable over the internet behind an HTTPS reverse proxy (assumed); the proxy overwrites the header named by `-ip-header`, whose last value GoCounter trusts; `-public`, `-counter`, mail, Search Console, and `GOCOUNTER_API_KEY` are off unless the operator enables them. The binary is deployed as a container running as non-root user 65532 with `/data` as its only volume, or directly by the operator. The database file, backups, flags, environment variables, and imported files are controlled by the local operator (assumed).

## Principals

- P1 Anonymous internet client: controls unauthenticated HTTP requests to tracking, pixel, counter, public-dashboard, login, passkey, and static routes, including bodies, query strings, headers, and cookies. Trusted for: nothing.
- P2 Tracked-site author: controls the script tag (`data-*`), `gocounterPage`, custom field values, and public page content that visitors' browsers send as hits. Trusted for: data for their own configured site only, subject to P1 controls.
- P3 Guest of a public site: an anonymous reader (a subset of P1) allowed to read statistics for sites listed in `-public`. Controls the same query parameters as the owner dashboard, but has no credential. Trusted for: read-only statistics of listed public sites.
- P4 Dashboard owner: the single authenticated account; proves the password and optional authenticator code, recovery code, or passkey. Controls all dashboard reads, exports, settings, goals, notes, page edits, ignore lists, and Search Console key management. Trusted for: full control of the GoCounter installation through the dashboard, except changes that require the server's filesystem or process.
- P5 Local operator: controls the process, flags, environment (`GOCOUNTER_PASSWORD`, `GOCOUNTER_API_KEY`, `GOCOUNTER_SMTP`), database file, backups, imported files, and `reset-signin`. Trusted for: full control of the host and data, including reading all secrets stored in the database.
- P6 External service or dependency author: controls responses from Google Search Console and the configured SMTP server, and content fetched from package/container registries by the build. Trusted for: protocol-compliant replies; treated as untrusted data by parsers and outbound clients.

## Assets

- A1 Visitor analytics data and owner content: page paths, titles, referrers, sources, campaigns, custom fields, goals, notes, search terms, and exports. Loss or disclosure harms the owner and visitors.
- A2 Authentication and service secrets: dashboard password hash, session-signing secret, TOTP secret, recovery codes, passkeys, Search Console private key, SMTP credentials, and `GOCOUNTER_API_KEY`. Disclosure or misuse grants access to the dashboard or external accounts.
- A3 Service availability and resources: process memory, CPU, database file, write queue, and disk space. GoCounter holds up to five million hits in memory and builds a DuckDB index.
- A4 Visitor privacy: IP addresses and full user agents are used transiently for a daily salted visitor id and geo lookup; they must not be stored, logged, exported, or linkable across days.
- A5 Release artifacts: the built container image published to `ghcr.io`, and its build/test pipeline.

## Wanted

- W1 Authentication bypass, session forgery, passkey/TOTP replay, or code reuse that lets P1 or P3 reach P4-only routes or state changes. Where: S2. Why: protects A1 and A2. (assumed)
- W2 Cross-site scripting, HTML/template injection, CSRF, or clickjacking that makes a logged-in owner act or leaks owner-only data through the dashboard or static UI. Where: S2, S3. Why: the dashboard displays untrusted page titles, fields, and notes in a browser. (assumed)
- W3 Disclosure of another site's data, owner-only notes, search terms, exports, or secrets to P1/P2/P3. Where: S2, S3, S5. Why: one dashboard serves private and public sites and stores external-service keys. (assumed)
- W4 Analytics-data poisoning or resource exhaustion through ingestion: writing to unconfigured sites, bypassing origin/size/rate controls, unbounded storage or index growth, or a single unauthenticated request stopping the service. Where: S1, S3. Why: P1 can send arbitrary traffic to public endpoints. (assumed)
- W5 Transient visitor identifiers leaking or becoming linkable across days, including IP addresses, user agents, unsalted stored values, logs, exports, or error messages. Where: S1, S2, S4. Why: README and guide promise no cookies and no stored IP addresses or full user agents; visitor ids change daily. (stated priority in README and docs/guide.md)
- W6 Secrets leaking through responses, logs, error text, backups, CSV exports, or overly broad filesystem/network access. Where: S2, S4, S5, S6. Why: the database and environment hold credentials for sign-in, Search Console, SMTP, and the ingest API. (assumed)
- W7 Malformed imported files, log lines, Search Console replies, or passkey/credential payloads causing crashes, arbitrary file access, or memory exhaustion. Where: S1, S2, S4, S5. Why: P6 and local imports feed parsers and decoders. (assumed)
- W8 Compromise of the published image through weak workflow permissions, unpinned actions, or untrusted build inputs. Where: S6. Why: owners deploy the published image. (assumed)

## Not wanted

- N1 Disclosure of statistics for sites the operator explicitly listed with `-public`, including the risk that filters narrow a small public site to one visit. Reason: accepted design documented for public sites. Source: docs/guide.md "Show statistics to everyone".
- N2 Actions by P5 or anyone with write access to the database file, backups, process environment, or command line, including reading stored secrets or changing flags. Reason: trusted local operator boundary documented as requiring the database to be kept as safe as a password. Source: docs/guide.md "Sign in with codes or passkeys" and "Back up".

## Validation

- V1 A finding names the request or file input, the principal that controls it, the handler/function chain, the missing or bypassed control with file and symbol, and the concrete crossed boundary or owner-observable result.
- V2 For authentication and state-change findings, show the route's wrapper in `internal/app/main.go` `App.routes`, whether `Auth.Require`, `App.readable`, or a public handler reaches it, and whether `Auth.confirmed`, `Auth.valid`, or a passkey ceremony check is skipped.
- V3 For injection or browser findings, show the source of the untrusted value, the exact sink or response header, and why the existing escaping, CSP, SameSite cookie, or content-type control fails.
- V4 For privacy findings, show where the value is read, stored, logged, or returned, and whether a documented invariant or export/response field contradicts the README/guide claim.
- V5 A parser or decoder finding must include the minimal failing input and the reachable route or command; include the existing test command that checks it (`go test -race ./...` or `npm --prefix ui test`) and a safe local proof, not a live endpoint probe.
- V6 A resource-exhaustion finding must show the request or file with its size/rate and the code that does not bound it; a single request must cause the claimed effect without relying on the operator's own loopback or database access.

## Surfaces

### S1 Tracking and ingestion endpoints

- paths: `internal/app/ingest.go`, `internal/app/api.go`, `ui/public/script.js`
- reached by: P1, P2
- input: `POST /api/event` JSON (`hit` fields `k,s,n,v,p,t,r,us,uc,w,d,y,x,f,lcp,inp,cls,ttfb,load`), `GET /pixel.gif` query parameters and `Referer`, `POST /api/hits` JSON plus `Authorization: Bearer GOCOUNTER_API_KEY`, headers `Origin`, `User-Agent`, `Accept-Language`, configured IP header; script reads location, DOM, canonical link, and owner-configured `data-*`/`gocounterPage`.
- invariants:
  - I1 `/api/event` enforces the per-IP limiter, bot and ignored-address checks, 16 KiB body limit, `validViewID`, and `hit.check`; `/pixel.gif` enforces the limiter, bot, ignored-address, and origin/referrer controls. Per-address limiters group IPv6 addresses by /64 and are bounded token buckets; User-Agent and Accept-Language are capped before parsing. Enforced: `internal/app/ingest.go` `Ingest.ServeHTTP`, `limitKey`, `limiter.Allow`, `isBot`, `requestSender`; `internal/app/api.go` `Ingest.Pixel`.
  - I2 `/api/hits` enforces the shared limiter before key comparison, requires `GOCOUNTER_API_KEY` in constant time, at most 4 MiB and 1000 hits, checks every hit, future time at most one minute, and a configured site. Enforced: `internal/app/api.go` `Ingest.API`, `internal/app/ingest.go` `hit.check`.
  - I3 A hit writes only a site in `-sites` with a browser `Origin` allowed for that site by `originAllowed`, or from a pixel whose `Referer` passes the same check in `Ingest.save`. Enforced: `internal/app/ingest.go` `Ingest.save`, `originAllowed`.
  - I4 Stored text and measurements are clipped and bounded: path 1000, title 500, name 200, detail 500, campaign 200, 20 fields with 50/200 name/value limits, seconds 4 hours, scroll 0..100, speed values capped at 10 minutes and CLS 100000. Enforced: `internal/app/ingest.go` `Ingest.event`, `measured`, `internal/app/fields.go` `newField`, `packFields`.
- sinks: DuckDB rows, in-memory index and aggregation, dashboard/CSV rendering of stored analytics, and the public visitor counter.

### S2 Authentication, owner API, and dashboard

- paths: `internal/app/auth.go`, `internal/app/codes.go`, `internal/app/passkeys.go`, `internal/app/main.go`, `internal/app/public.go`, `internal/app/stats.go`, `internal/app/pages.go`, `internal/app/goals.go`, `internal/app/ignore.go`, `internal/app/export.go`, `internal/app/search.go`, `internal/app/store.go`, `ui/src/**`
- reached by: P1 (login/passkey endpoints), P4 (owner reads and edits), P3 (shared read routes)
- input: login password/code JSON, passkey ask/login/add/added/delete payloads and `Origin`, session cookie `gocounter`, owner settings/goal/note/page/ignore/search-key requests, dashboard query parameters.
- invariants:
  - I5 Every owner-only route in `internal/app/main.go` `App.routes` is wrapped with `Auth.Require`; only the explicitly public tracking, login/passkey, counter, viewer, readable stats/compare, and static routes are outside it. Enforced: `internal/app/main.go` `App.routes`.
  - I6 Session cookies are HMAC-signed with a key derived from stored `session_secret` and the password, checked for signature and expiry, HttpOnly, SameSite=Strict, and Secure on HTTPS; changing security factors with `endSessions` or signing out with a valid cookie rotates the secret, and freshly issued cookies are signed with the key that authorized the login or change. Enforced: `internal/app/auth.go` `Auth.valid`, `Auth.sessionGen`, `Auth.keyFrom`, `Auth.changeGen`, `Auth.startWith`, `Auth.Login`, `passwordSession`, `Auth.Logout`, `Auth.setCookie`; `internal/app/passkeys.go` `PasskeyLogin`.
  - I7 Password checks are constant-time and limited to 10 attempts per minute per address (/64 for IPv6) and 60 attempts per minute across all addresses; TOTP codes accept one step around now, are single-use via `LastStep`, are globally limited to 10 attempts per hour, and recovery codes are 80-bit random values stored only as salted-length SHA-256 hashes and consumed once. A changed password clears stored codes and passkeys; the database keeps only a PBKDF2-SHA256 tag of the password (600,000 rounds) to notice the change. Enforced: `internal/app/auth.go` `Auth.readSmall`, `checkPassword`, `Auth.limit`, `Auth.passwords`, `NewAuth`, `samePassword`; `internal/app/codes.go` `matchCode`, `checkCode`, `newRecovery`.
  - I8 Passkey ceremonies are single-use, expire after five minutes, keep at most 1000 entries by evicting the oldest, bind the browser's own origin (its `Origin` header; for a GET without one, Host and TLS or `X-Forwarded-Proto`, never a query parameter) and ceremony kind (`signingIn`/`addingKey`), reject counter rollback, and passkey/code changes require the password via `Auth.confirmed` before mutating factors. State-changing owner requests recheck the session key generation after reading their body. Enforced: `internal/app/passkeys.go` `ceremonies.begin`, `ceremonies.end`, `requestOrigin`, `relyingParty`, `PasskeyLogin`; `internal/app/codes.go` `Auth.confirmed`; `internal/app/auth.go` `Auth.changeReq`, `Auth.guard`.
  - I9 Mutating requests read bounded bodies with `http.MaxBytesReader`; request values used in SQL are bound arguments, and column names come only from fixed maps. Enforced: handlers in `internal/app/main.go`, `internal/app/stats.go` `ParseQuery`, `statsSQL`, `breakdowns`.
  - I10 Every response passes through the security-header wrapper: CSP `default-src 'self'`, `base-uri 'none'`, `form-action 'self'`, `frame-ancestors 'none'`, `nosniff`, `Referrer-Policy: same-origin`, and `X-Robots-Tag: noindex`. Enforced: `internal/app/main.go` `App.routes`.
  - I11 `handleStats` removes notes for non-owners, `/api/export.csv`, `/api/search`, `/api/settings`, and all mutations require `Auth.Require`, and `/api/security` returns passkey metadata and counts, never secrets. Enforced: `internal/app/stats.go` `handleStats`, `internal/app/main.go` `App.routes`, `internal/app/auth.go` `Auth.Security`.
- sinks: session cookie issuance, factor and key persistence in DuckDB meta, password/TOTP/passkey verification, CSV export, JSON API responses, and React-rendered dashboard content.

### S3 Public guest reads and visitor counter

- paths: `internal/app/public.go`, `internal/app/stats.go`, `internal/app/counter.go`, `internal/app/ignore.go`, `ui/src/**`
- reached by: P1, P3
- input: `site`, `from`, `to`, `tz`, `hours`, `unit`, `goal`, `f.*`, `search`, `path` query parameters; `Origin`/`Referer` and client address headers on counters and stats.
- invariants:
  - I12 `App.readable` allows a guest only when the requested site is in the viewer's public site list; it enforces the 60 requests/minute per-address (/64 for IPv6) guest limiter and a two-request concurrency limit, otherwise delegates to `Auth.Require`. Enforced: `internal/app/public.go` `App.readable`, `App.viewer`, `newGuestLimits`; `internal/app/ingest.go` `limitKey`, `limiter.Allow`.
  - I13 Guests can read only statistics and comparisons for public sites; notes, exports, search terms, settings, goals mutations, and ignore lists require owner authentication. Enforced: `internal/app/stats.go` `handleStats`, `internal/app/main.go` `App.routes`.
  - I14 Counters answer only for sites in `-counter` or `-public`, expose only the requested page/site visitor and view counts, cache each site for one minute, and set `Access-Control-Allow-Origin: *` deliberately. Enforced: `internal/app/counter.go` `App.handleCounter`, `counters.of`, `countPages`.
  - I15 Query parsing rejects unknown sites, invalid time zones, invalid/too-long ranges, invalid units, too many filters (20 total, 12 field filters), and filters or searches that are too long before reading the database. Enforced: `internal/app/stats.go` `ParseQuery`, `internal/app/main.go` `App.handleStats` / `App.handleCompare`.
- sinks: JSON statistics, compare series, counter JSON/SVG, and read-only dashboard rendering.

### S4 Imports, exports, and local administration

- paths: `internal/app/main.go`, `internal/app/import.go`, `internal/app/export.go`, `internal/app/logs.go`, `internal/app/goatcounter.go`, `internal/app/retention.go`, `internal/app/store.go`, `internal/app/fields.go`
- reached by: P4 (owner export), P5 (local CLI/import/restore/config), P6 (file contents if imported by operator)
- input: CSV exports, GoatCounter JSON/CSV/gzip/zip archives, nginx/Apache/Caddy log files, CLI flags and environment variables, database file and backup paths.
- invariants:
  - I16 Export headers and column counts are recognized only from the fixed `exportColumns`/`exportWidths`; exported cells escape formula-leading characters and restore reverses that losslessly; malformed rows, including seconds outside 0..4 hours or scroll outside 0..100, abort restore; every restoring/importing mutation runs in one transaction through `Store.change` or `Restore`. Enforced: `internal/app/export.go` `exportWidth`, `csvCell`, `csvValue`, `exportedHit`, `readExport`, `Store.Restore`; `internal/app/store.go` `Store.change`, `Store.commit`.
  - I17 Log import accepts only GET 200/304 non-file responses, caps line buffer at 1 MiB, skips bots, ignored addresses, spam referrers, wrong hosts, and duplicates, and derives deduplication ids without IP or user agent. Enforced: `internal/app/logs.go` `logLine.isPage`, `Ingest.ImportLog`.
  - I18 DuckDB is opened with external access disabled and a 1 GB memory limit; the operator controls the database path and imports. Enforced: `internal/app/store.go` `OpenStore`.
  - I19 `reset-signin` removes authenticator codes, passkeys and sessions while keeping the password; changing `GOCOUNTER_PASSWORD` also clears codes and passkeys; changing config is a local operator action. Enforced: `internal/app/main.go` `resetSignInCmd`, `internal/app/auth.go` `ResetSignIn`, `NewAuth`.
- sinks: DuckDB file, CSV download, import/restore writes, retention deletes, in-memory index rebuilds, and process command execution environment.

### S5 Search Console and mail integrations

- paths: `internal/app/search.go`, `internal/app/mail.go`
- reached by: P4, P5, P6
- input: owner-uploaded Google service-account JSON key, DNS verification requests, Google HTTPS API responses, SMTP URL/password from environment/flags, mail destinations from flags, and outgoing SMTP replies.
- invariants:
  - I20 Search Console settings, key upload/removal, DNS record requests, and verification are owner-only; a key is stored only after Google accepts it, a flag-provided key cannot be changed in Settings, the service-account parser requires a service_account JSON with an RSA private key and uses a fixed Google token endpoint instead of the uploaded `token_uri`. Enforced: `internal/app/main.go` `App.routes`, `internal/app/search.go` `handleSearchKey`, `searchLink.set`, `errSearchFlag`, `ParseSearchConsole`.
  - I21 Google API responses are read with an 8 MiB limit, requests use a 20-second HTTP client timeout, tokens expire after about an hour, and cached terms expire after one hour. Enforced: `internal/app/search.go` `SearchConsole.do`, `newToken`, `rows`.
  - I22 Mail recipients and sender come only from `-mail-to`/`-mail-from`, not from request data; SMTP configuration must be `smtp://` or `smtps://` with a host. Enforced: `internal/app/mail.go` `mailFlags`, `Mailer.run`, `Mailer.report`, `Mailer.alert`.
- sinks: outbound HTTPS to the configured token/API URLs, SMTP delivery with analytics summaries, and storage of the key/SMTP configuration in DuckDB meta or environment.

### S6 Build and release pipeline

- paths: `Dockerfile`, `compose.yaml`, `.github/workflows/image.yml`, `go.mod`, `go.sum`, `ui/package.json`, `ui/package-lock.json`
- reached by: P5, P6
- input: repository commits and tags, GitHub Actions configuration, Go/npm dependency manifests and lockfiles, base images, build arguments `VERSION`/`COMMIT`.
- invariants:
  - I23 Workflow actions are pinned to full commit SHAs, top-level permissions are empty, the job has only `contents: read` and `packages: write`, and it runs only from the approved repository/server. Enforced: `.github/workflows/image.yml`.
  - I24 The runtime image is distroless non-root (user 65532) with no shell or package manager and only the binary and `/data`; compose binds the published port to `127.0.0.1` and requires `GOCOUNTER_PASSWORD`. Enforced: `Dockerfile`, `compose.yaml`.
  - I25 Go and UI dependencies are locked in `go.sum` and `ui/package-lock.json`; the image build compiles the checked-in sources and runs vet/tests before publishing, with the UI build embedded in `internal/app/web`. Enforced: `Dockerfile`, `.github/workflows/image.yml`, `ui/package-lock.json`, `go.sum`.
- sinks: container image build and push to `ghcr.io`, and deployment environment secrets.

## Global invariants

- G1 Visitor IP addresses and full user agents are used only while handling a hit to derive the daily salted visitor id and geo/country information; no event row contains an IP address or full user agent. Enforced: `internal/app/ingest.go` `Ingest.event`, `salt.visitor`, `location`; `internal/app/store.go` schema.
- G2 Every state-changing or deleting store operation either commits atomically and invalidates the in-memory index or leaves data unchanged; read-only statistics cannot write. Enforced: `internal/app/store.go` `Store.Append`, `Store.change`, `Store.commit`, `Store.SetMeta`, `indexes.forget`.
- G3 Passwords, session keys, TOTP secrets, recovery-code hashes, passkey private material, Search Console key, SMTP password, and API key are never included in dashboard API responses or logs; `Auth.Security` returns only metadata and counts. Enforced: `internal/app/auth.go` `Auth.Security`, `internal/app/public.go` `handleViewer`, `internal/app/mail.go` `mailFlags`, `internal/app/search.go` `searchState`.
- G4 The tracking script stores nothing except the opt-out key `gocounter-skip` in local storage after the server checks a per-site owner token, uses no cookies, leaves bare or guessed skip fragments inert, and sends only the configured site's analytics and measurement fields. Enforced: `ui/public/script.js` `send`, `gocounter`, `applySkip`; `internal/app/ignore.go` `skipToken`, `handleSkip`; `internal/app/main.go` `App.routes`.
