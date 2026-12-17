# Glossary: Brazilian Portuguese (pt-BR)

File: `ui/src/locales/pt-BR.json`. Dates and numbers come from Intl with `pt-BR`.

## Form of address

"Você", with verbs in the third person ("Escolha um período", "Seus códigos"). This is how Brazilian software and Google products speak to users. Never "tu" or European forms.

## Core terms

| English | pt-BR | Notes |
|---|---|---|
| visitor | visitante | |
| view (page view) | visualização | as in Google Analytics |
| page | página | |
| source | origem | GA4 term; feminine |
| channel | canal | |
| referring page | página de referência | |
| campaign | campanha | |
| entry page | página de entrada | |
| event | evento | |
| goal | meta | GA term; feminine ("alcançada") |
| note | anotação | GA term for notes on the chart |
| reading time | tempo de leitura | after a value: "de tempo de leitura" |
| Finished | Até o fim | works as label and after a value: "42% até o fim" |
| One page only | Só uma página | after a value: "61% só uma página" |
| period | período | |
| filter | filtro | "Limpar filtros" |
| dashboard | painel | |
| settings | configurações | |
| sign in / sign out | entrar / sair | the section and the act: "login" |
| passkey | chave de acesso | Google and Apple pt-BR term |
| authenticator app | app autenticador | |
| recovery code | código de recuperação | |
| public site | site público | |
| guests (of a public site) | quem vê sites públicos | avoid "convidados" |
| export | exportar | "Exportar CSV" |
| colour theme | cores (heading), tema | |
| appearance: light / dark / same as system | claro / escuro / igual ao sistema | |
| search terms | termos de pesquisa | |
| busiest times | horários de pico | |
| page speed | velocidade (tab), velocidade das páginas | |
| browser / system / device | navegador / sistema / dispositivo | |
| custom fields | campos personalizados | |
| change (column) | variação | |
| share (column) | taxa / proporção | "Taxa" as a column head |
| delete / remove / merge | excluir / remover / mesclar | "Excluir" for data, "Remover" for passkeys and filters |
| save | salvar | |
| try again | tentar de novo | |
| unknown, direct | desconhecido, direto | "Direto ou desconhecido" |

## Joined sentences

`summary.visitors.*` takes `{period}` from `stats.phrase.*` and `{before}` from `stats.before.*`. The `before` phrases carry their own preposition ("nos 30 dias anteriores", "no ano anterior", "ontem até este horário"), so the main sentence says "a mais do que {before}", "praticamente o mesmo que {before}", "o número registrado {before}". Keep this if you change either side. `{period}` phrases start with their preposition too ("nos últimos 30 dias", "em 3 de maio", "hoje").

## Punctuation and numbers

- Sentence case for labels, buttons and headings.
- Curly quotes “ ” and the ellipsis character …, as in the English.
- Never write digits or % yourself; Intl formats them (1.204; 34%; 14:05).
- Plurals: pt "one" covers 0 and 1 (and 1,5). Add `=0` with the plural text where zero can appear, as in `hours.views`. "many" may be left out; it falls back to "other".

## Avoid

- European Portuguese: ecrã, ficheiro, utilizador, guardar (for save), registo, telemóvel.
- "Deletar"; use "excluir".
- "ou melhor" in the sense "or better": in Portuguese it means "or rather".
- Exclamation marks and marketing tone.
- Translating code, attribute names, options and product names (data-gocounter-event, -geoip, utm_campaign, GoCounter, Google Search Console).
