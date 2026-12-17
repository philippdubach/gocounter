import { chosenLanguage, setLanguage } from "@/lib/i18n"

// Each language is its own file, loaded only by those who read it.
const files = import.meta.glob<Record<string, string>>("./locales/*.json", {
  import: "default",
})

export async function loadLanguage() {
  const language = chosenLanguage()
  const load = files[`./locales/${language.code}.json`]
  let messages: Record<string, string> = {}
  try {
    if (load) messages = await load()
  } catch {
    // Without the file, the English texts in the code show.
  }
  setLanguage(language, messages)
}
