import { test } from "node:test"
import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import {
  parse,
  TYPE,
  type MessageFormatElement,
} from "@formatjs/icu-messageformat-parser"
import { languages } from "../src/lib/i18n.ts"

// npm run messages writes i18n/messages.json from the code; every language
// has to say each of them, with the same values and tags.
const source: Record<string, { defaultMessage: string }> = JSON.parse(
  readFileSync(new URL("../i18n/messages.json", import.meta.url), "utf8")
)
const folder = new URL("../src/locales/", import.meta.url)

// The names of values and tags a message uses, and the plural forms it
// needs.
function parts(elements: MessageFormatElement[], found = new Set<string>()) {
  for (const e of elements) {
    switch (e.type) {
      case TYPE.argument:
      case TYPE.number:
      case TYPE.date:
      case TYPE.time:
        found.add(e.value)
        break
      case TYPE.tag:
        found.add(`<${e.value}>`)
        parts(e.children, found)
        break
      case TYPE.plural:
      case TYPE.select:
        found.add(e.value)
        assert.ok(e.options.other, `${e.value} needs an “other” form`)
        for (const o of Object.values(e.options)) parts(o.value, found)
        break
    }
  }
  return found
}

test("every language has a file, and every file a language", () => {
  const files = readdirSync(folder).map((f) => f.replace(/\.json$/, ""))
  assert.deepEqual(files.sort(), languages.map((l) => l.code).sort())
})

for (const { code } of languages) {
  test(`${code} says every message, with the same values`, () => {
    const messages: Record<string, string> = JSON.parse(
      readFileSync(new URL(`${code}.json`, folder), "utf8")
    )
    assert.deepEqual(
      Object.keys(messages).sort(),
      Object.keys(source).sort(),
      "run npm run messages, then translate what is new"
    )
    for (const [id, { defaultMessage }] of Object.entries(source)) {
      const want = [...parts(parse(defaultMessage))].sort()
      const got = [...parts(parse(messages[id]))].sort()
      assert.deepEqual(got, want, `${code} ${id}`)
    }
  })
}
