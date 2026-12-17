import {
  createIntl,
  createIntlCache,
  type IntlShape,
  type MessageDescriptor,
} from "react-intl"

// The languages of the dashboard. Each device chooses its own, like light and
// dark; the browser's languages decide until someone picks one. code names the
// file in src/locales, intl what dates and numbers follow.
export const languages = [
  { code: "en-US", name: "English (US)", intl: "en-US" },
  { code: "en-GB", name: "English (UK)", intl: "en-GB" },
  { code: "de", name: "Deutsch", intl: "de" },
  { code: "es", name: "Español", intl: "es" },
  { code: "fr", name: "Français", intl: "fr" },
  { code: "pt-BR", name: "Português (Brasil)", intl: "pt-BR" },
  { code: "id", name: "Bahasa Indonesia", intl: "id" },
  { code: "zh-CN", name: "简体中文", intl: "zh-CN" },
] as const

export type Language = (typeof languages)[number]
export type LanguageCode = Language["code"]

const remembered = "gocounter-language"

// The language this page shows, fixed until it loads again.
export function chosenLanguage(): Language {
  let saved: string | null = null
  try {
    saved = localStorage.getItem(remembered)
  } catch {
    // Without storage the browser decides.
  }
  const exact = languages.find((l) => l.code === saved)
  if (exact) return exact
  for (const tag of typeof navigator === "undefined"
    ? []
    : navigator.languages) {
    const found = match(tag)
    if (found) return found
  }
  return languages[0]
}

function match(tag: string): Language | undefined {
  const lower = tag.toLowerCase()
  const exact = languages.find((l) => l.code.toLowerCase() === lower)
  if (exact) return exact
  const [base, region] = lower.split("-")
  if (base === "en")
    // British spelling for the Commonwealth, American for the rest.
    return languages.find(
      (l) =>
        l.code ===
        (["gb", "uk", "ie", "au", "nz", "in", "za", "sg"].includes(region)
          ? "en-GB"
          : "en-US")
    )
  return languages.find((l) => l.code.split("-")[0].toLowerCase() === base)
}

// Saves the choice and loads the page again in that language.
export function chooseLanguage(code: LanguageCode) {
  try {
    localStorage.setItem(remembered, code)
  } catch {
    // The choice then lasts only for this page.
  }
  location.reload()
}

const cache = createIntlCache()
// A missing text falls back to English; test/locales.test.ts finds them first.
const onError = (e: { code: string }) => {
  if (e.code !== "MISSING_TRANSLATION") console.error(e)
}
let intl: IntlShape = createIntl(
  { locale: "en-US", messages: {}, onError },
  cache
)
let current: Language = languages[0]

// Called once, before the dashboard loads, with the file of the language.
export function setLanguage(
  language: Language,
  messages: Record<string, string>
) {
  current = language
  intl = createIntl(
    { locale: language.intl, messages, defaultLocale: "en-US", onError },
    cache
  )
  document.documentElement.lang = language.code
  document.documentElement.dir = "rtl" in language ? "rtl" : "ltr"
}

export const language = () => current
export const locale = () => current.intl

// Every text a person sees goes through t, with an id, the English text and a
// description for translators. With values that are elements it returns them.
export const t = ((
  descriptor: MessageDescriptor,
  values?: object,
  opts?: object
) =>
  intl.formatMessage(
    descriptor,
    values as never,
    opts as never
  )) as IntlShape["formatMessage"]

// Numbers, lists and the like in the language of the page.
export const formats = () => intl
