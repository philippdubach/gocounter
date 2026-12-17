# German glossary (de)

For people in Germany, Austria and Switzerland. Use one German term per concept.

## Form of address

Informal "du", lower case ("deine", "dich"). Shopify, the German WordPress (de_DE) and GitHub address German site owners with "du"; Matomo still uses "Sie". GoCounter's English is plain and personal, and "du" fits that tone. Imperatives: "Wähle …", "Füge … hinzu", "Prüfe …". Status lines on buttons use the passive "Wird gespeichert…", not "Speichere…".

## Core terms

| English | German | Note |
|---|---|---|
| visitor, visitors | Besucher | Same form in singular and plural; dative plural "Besuchern" after "mit", "von" |
| view, views | Aufruf, Aufrufe | Short for Seitenaufruf; keeps column heads short |
| visit | Besuch | |
| page | Seite | |
| site | Website | Not "Seite" (that is a page) |
| source | Quelle | |
| channel | Kanal, Kanäle | |
| referring page | Verweisende Seite | |
| campaign | Kampagne | `utm_campaign` stays as is |
| entry page | Einstiegsseite | |
| event | Ereignis | |
| goal | Ziel | |
| note | Notiz | |
| reading time | Lesezeit | |
| Finished | Ganz gelesen | Share of views read to the end |
| One page only | Nur eine Seite | Bounce rate; avoid "Absprungrate" |
| busiest times | Stoßzeiten | |
| page speed | Geschwindigkeit | |
| search terms | Suchbegriffe | |
| service account, key file | Dienstkonto, Schlüsseldatei | Google Cloud's German terms |
| Search Console menus | „Einstellungen“, „Nutzer und Berechtigungen“, „Eingeschränkt“ | As Search Console shows them in German |
| custom fields | Eigene Felder | |
| period | Zeitraum | |
| filter | Filter | Plural also "Filter" |
| change (column) | Änderung | |
| share (noun) | Anteil | |
| chart | Diagramm | |
| dashboard | Dashboard | |
| settings | Einstellungen | |
| appearance | Darstellung | Light "Hell", dark "Dunkel", same as system "Wie im System" |
| colours, theme | Farben, Farbschema | |
| sign in / sign out | Anmelden / Abmelden | The setting section is "Anmeldung" |
| password | Passwort | |
| passkey | Passkey | |
| authenticator app | Authenticator-App | |
| authenticator codes | Authenticator-Codes | |
| recovery code | Wiederherstellungscode | |
| public site | öffentliche Website | |
| guest | Gast, Gäste | |
| export CSV | CSV exportieren | |
| merge | Zusammenführen | |
| tab | Tab | |
| device, system | Gerät, System | |

## Punctuation and numbers

- Quotation marks „…“; the ellipsis "…" as one character, without a space before it.
- Nouns capitalised. Fragments that continue a sentence (`stats.phrase.*`, `stats.before.*`, the `.after` metric names) start lower case unless they begin with a noun.
- The code formats numbers, dates and percentages for `de`: "4.318", "2,5", "34 %", "3. Mai". Where the English writes digits, write the percent with a space: "90 %".
- Times-as-many: "{times}-mal so viele".
- Use ß as in Germany.

## Joined sentences

`summary.visitors.*` joins `stats.phrase.*` (period) and `stats.before.*` (comparison). The comparison fragments carry their own preposition so every pair works after "mehr als", "weniger als", "so viele wie":

- period: "heute", "am 3. Mai", "vom 3. Mai bis 9. Mai", "in den letzten 30 Tagen"
- before: "gestern um diese Zeit", "am Tag davor", "in den 30 Tagen davor", "im Jahr davor"

`noData.noVisits` uses the same period fragments: "Keine Besuche heute".

## Avoid

- "Sie" and mixing forms.
- "Seitenaufrufe", "Absprungrate", "Verweildauer", "Referrer": either too long for column heads or not what GoCounter measures.
- "Webseite" for a whole site; "Klick" verbs such as "klicke hier".
- Exclamation marks and marketing words.
