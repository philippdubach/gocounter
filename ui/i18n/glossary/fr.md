# Glossary: French (fr)

File: `ui/src/locales/fr.json`. Dates and numbers come from Intl with `fr` (1 204 ; 34 % ; 14:05 ; 3 mai). One file for France, Belgium, Switzerland and Canada, so avoid words only one of them uses.

## Form of address

"Vous", with the imperative for instructions ("Choisissez une période", "Ajoutez cette ligne"). French software always says "vous" to users it does not know; "tu" would sound casual. Buttons and menu items use the infinitive ("Se connecter", "Exporter en CSV", "Ajouter une note"), as in Google, Apple and Microsoft French.

## Core terms

| English | French | Notes |
|---|---|---|
| visitor | visiteur | "0 visiteur", "1 visiteur", "2 visiteurs" |
| view (page view) | page vue, pages vues | column and metric "Pages vues"; never "vue" alone |
| page | page | |
| source | source | "Direct ou inconnu" for the empty one |
| channel | canal, canaux | |
| referring page | page référente | |
| campaign | campagne | |
| entry page | page d’entrée | |
| event | événement | traditional spelling, not "évènement" |
| goal | objectif | masculine: "atteint" |
| note | note | |
| view after a value | page vue, pages vues | "1 page vue", "1 204 pages vues" |
| reading time | temps de lecture | after a value: "1 min 20 s de lecture" |
| Finished | Lu en entier | after a value: "42 % lu en entier" |
| One page only | Une seule page | after a value: "61 % une seule page" |
| metric | indicateur | |
| period | période | "sur cette période", "au cours des 30 derniers jours" |
| filter | filtre | "Effacer les filtres" |
| dashboard | tableau de bord | |
| settings | paramètres | |
| sign in / sign out | se connecter / se déconnecter | the section: "Connexion" |
| passkey | clé d’accès | Apple, Google and Microsoft French term; feminine |
| authenticator app | application d’authentification | |
| authenticator codes | codes d’authentification | |
| recovery code | code de récupération | |
| public site | site public | |
| guests (of a public site) | invités | not "visiteurs", which are counted people |
| export (verb / noun) | exporter / exportation | "Exporter en CSV" |
| colour theme | couleurs (heading), thème | |
| appearance: light / dark / same as system | clair / sombre / comme le système | |
| search terms | requêtes | Google Search Console French term |
| busiest times | heures d’affluence | |
| page speed | vitesse des pages | |
| browser / system / device | navigateur / système / appareil | |
| custom fields | champs personnalisés | |
| change (column) | évolution | |
| share (column) | part | |
| clicked (search column) | taux de clic | |
| place (search column) | position | |
| delete / remove / merge | supprimer / retirer / fusionner | "Supprimer" for data, "Retirer" for passkeys, filters and pages in a comparison |
| save | enregistrer | |
| try again | réessayer | |
| QR code | code QR | |

## Joined sentences

`summary.visitors.*` takes `{period}` from `stats.phrase.*` and `{before}` from `stats.before.*`. Each fragment carries its own preposition or article:

- period: "au cours des 30 derniers jours", "aujourd’hui", "le 3 mai", "du 3 mai au 9 mai"
- before: "sur les 30 jours précédents", "sur les 24 heures précédentes", "l’année précédente", "la veille", "la veille à la même heure"

The main sentence says "{change} de plus que {before}", "à peu près autant que {before}", "{times} fois plus que {before}". No `before` fragment may start with a vowel, because "que" would then need elision ("qu’hier"); that is why "yesterday by this time" is "la veille à la même heure".

## Punctuation and numbers

- Narrow no-break space (U+202F) before : ; ? ! and inside « ». Use « » for quotes, ’ for the apostrophe (so ICU needs no escaping) and the ellipsis character ….
- Sentence case for every label, button and heading.
- Never write digits or % yourself; Intl formats them. Exceptions copy the English: "90 %", "10 secondes", "3 pages vues sur 4".
- Plurals: one (0 and 1), many (round millions; same text as other), other.

## Avoid

- Anglicisms where French has a common word: "newsletter" (use "lettre d’information"), "login", "dashboard", "bounce", "referrer", "tracker" in text.
- "Vous êtes connecté" and other forms that need the reader's gender; rephrase ("Votre session est toujours ouverte").
- Title case and exclamation marks.
- Translating code, attributes, options and English guide headings: `data-gocounter-event`, `-geoip`, `load`, `utm_campaign`, "Search terms" in docs/guide.md.

## Search Console

- service account / key file: compte de service / fichier de clé (Google Cloud French terms)
- Search Console menus, as Google shows them in French: Paramètres, Utilisateurs et autorisations, accès « Restreint »
- The settings section is "Requêtes", like the dashboard tab.
