# Glossary: Indonesian (id)

## Address and register

Use "Anda" (capital A) whenever the text speaks to the reader, as Google and Tokopedia do. Keep the register plain and short: no "silakan", no "mohon", no "kami". Buttons are verbs without "Anda" (Simpan, Hapus, Coba lagi). Progress labels use the me- verb with an ellipsis (Menyimpan…, Menghapus…), or "Sedang …" where the bare verb would read as the button itself (Sedang masuk…).

## Core terms

| English | Indonesian | Note |
|---|---|---|
| visitor | pengunjung | never "pengunjung-pengunjung"; numbers carry the plural |
| visit | kunjungan | |
| view (page view) | tayangan | as in Google Analytics; "tayangan halaman" if it must be explicit |
| page | halaman | |
| source | sumber | |
| channel | saluran | as in GA ("grup saluran") |
| referring page | halaman perujuk | |
| campaign | kampanye | |
| entry page | halaman masuk | |
| event | peristiwa | as in GA4 Indonesian |
| goal | sasaran | as in GA Indonesian; not "tujuan" (means destination) |
| note | catatan | |
| reading time | waktu baca | |
| Finished | Selesai / selesai | column, metric and the word after a value ("42% selesai") |
| One page only | Hanya satu halaman | the bounce rate; never "rasio pentalan" here |
| period | periode | |
| filter | filter (noun and verb) | "Filter menurut …" |
| dashboard | dasbor | |
| settings | Setelan | Google's term; not "Pengaturan" |
| sign in (action) | Masuk | sign out: Keluar |
| sign-in (noun, state) | login | "Setelan login", "Anda masih login" |
| password | sandi | Google's term; "pengelola sandi" for password manager |
| passkey | kunci sandi | Google's term |
| authenticator app | aplikasi autentikator | |
| authenticator codes | kode autentikator | on: aktif, off: nonaktif |
| recovery code | kode pemulihan | |
| public site | situs publik | guests: tamu |
| export / import | ekspor / impor | "Ekspor CSV" |
| theme / colours | tema / Warna | |
| appearance (light/dark) | Tampilan (Terang/Gelap) | |
| chart | grafik | bar chart: Batang, line chart: Garis |
| search terms | kata kunci | |
| device, browser, system | perangkat, browser, sistem | "browser", not "peramban" |
| custom fields | kolom kustom | |
| traffic | trafik | |
| Edit | Edit | Google ID uses "Edit", not "Sunting" |
| link, bookmark | link, bookmark | established loanwords; not "tautan" in this UI |

## Punctuation and numbers

- Numbers, dates and percentages come from Intl for `id` (1.204; 4,5; 34%); never type digits into a message unless the English has them.
- Ellipsis is the single character "…". Quotes are curly “…”.
- Plurals: Indonesian has only `other`. Keep `{n, plural, other {# pengunjung}}`; do not add `one`. `=0` branches may stay.
- Lower case for fragments that join a sentence (stats.phrase.*, stats.before.*, *.after).
- Hours: "pukul 14.00" style comes from Intl; write "{day} pukul {hour}".

## Sentence fragments

`summary.visitors.*` + `stats.phrase.*` + `stats.before.*` give, for example, "1.204 pengunjung dalam 30 hari terakhir, 34% lebih banyak dibanding 30 hari sebelumnya." and "… hari ini, … dibanding kemarin pada jam yang sama." `noData.noVisits` gives "Tidak ada kunjungan dalam 30 hari terakhir". Keep every phrase usable after a noun and after "dibanding".

## Words to avoid

- "Pengaturan" (use Setelan), "kata sandi" (use sandi), "peramban", "tautan", "sunting".
- "Hari ini" for "this day": it means "today". Use "hari itu".
- Reduplicated plurals after numbers, stiff forms such as "dimohon", "Anda dapat melakukan", and exclamation marks.
