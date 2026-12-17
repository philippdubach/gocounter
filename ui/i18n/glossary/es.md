# Spanish (es) glossary

Neutral Spanish for readers in Spain and Latin America alike. Pick words that read the same in Madrid, Mexico City and Buenos Aires.

## Form of address

"Tú" throughout (imperatives such as "Elige", "Agrega", "Inténtalo de nuevo"; "tu navegador"). Most current software in Spanish (Google, Apple, GitHub) uses "tú", and GoCounter talks to one person about their own site. Never mix in "usted" or "vos".

## Terms

| English | Spanish | Notes |
|---|---|---|
| visitor | visitante | |
| view (page view) | vista | As in Google Analytics 4 in Spanish |
| page | página | |
| source | fuente | |
| channel | canal | |
| referring page | página de referencia | |
| campaign | campaña | |
| entry page | página de entrada | |
| event | evento | |
| goal | objetivo | Verb: "alcanzar un objetivo". Not "meta" |
| note | nota | |
| reading time | tiempo de lectura | After a value: "1 min 20 s de lectura" |
| Finished | Hasta el final | After a value: "42 % hasta el final" |
| One page only | Solo una página | "solo" without accent (RAE 2010) |
| period | periodo | Not "período", to keep one spelling |
| filter | filtro / filtrar | "Quitar filtros" for clear filters |
| dashboard | panel | |
| settings | Configuración | Not "Ajustes" |
| sign in / sign out | iniciar sesión / cerrar sesión | Heading: "Inicio de sesión" |
| passkey | llave de acceso | As Apple and Google use it; feminine ("agregada") |
| authenticator app | aplicación de autenticación | |
| authenticator codes | códigos de autenticación | |
| recovery code | código de recuperación | "Generar" for make new codes |
| public site | sitio público | |
| guest | invitado | |
| export | exportar ("Exportar CSV") | |
| colour theme | tema de colores; heading "Colores" | Theme names are masculine ("Clásico") |
| appearance: light / dark / same as system | Apariencia: Clara / Oscura / Igual que el sistema | |
| chart | gráfico | Not "gráfica" |
| busiest times | horas con más visitas | Avoids "hora punta" / "hora pico" |
| page speed | velocidad (de las páginas) | Ratings: Bueno, Regular, Deficiente |
| device / browser / system | dispositivo / navegador / sistema | |
| add | agregar | Not "añadir" |
| delete / remove | eliminar / quitar | Delete data: eliminar; take off a list: quitar |
| merge (pages) | fusionar | |
| try again | Reintentar / Inténtalo de nuevo | |
| click | clic, hacer clic | Never "pinchar" |
| phone | teléfono | Not "móvil" or "celular" |
| enter (a code) | escribir | Not "introducir" or "ingresar" |

## Joined sentences

`summary.visitors.*` + `stats.phrase.*` + `stats.before.*` make one sentence: "4318 visitantes en los últimos 30 días, un 34 % más que en los 30 días anteriores." The `stats.before.*` fragments therefore carry their own "en" where Spanish needs it ("en las 24 horas anteriores", but "el día anterior", "ayer a la misma hora"). `stats.phrase.*` starts with its own preposition or article ("el 3 de mayo", "del 3 de mayo al 9 de mayo", "hoy").

## Punctuation and numbers

- Opening ¿ and ¡ (there are no exclamations in the UI).
- Quotes: curly “…”, as in the English source.
- Sentence case for every label, tab and button.
- Ellipsis: one character "…".
- Write no digits or % signs except where the English has them; Intl (locale `es`) formats numbers ("1204", "4,5", "34 %"). Where a % is written by hand, put a no-break space before it ("90 %").
- Spanish puts an article before percentages in running text ("el 35 %").

## Avoid

Regional words: ordenador/computadora, móvil/celular, pinchar, coger, añadir vs agregar (use agregar), introducir/ingresar (use escribir), hora punta/pico. Also "usted", English title case, exclamation marks, and calques such as "rebote" for "One page only".
