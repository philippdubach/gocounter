import assert from "node:assert/strict"
import test from "node:test"
import { languages, setLanguage, t } from "../src/lib/i18n.ts"
import type { Unit } from "../src/lib/stats.ts"

// How each label reads when it gets a formatter of its own.
function label(locale: string, d: Date, unit: Unit, long: boolean) {
  const month = long ? "long" : "short"
  const weekday = long ? "long" : undefined
  switch (unit) {
    case "minute":
      return d.toLocaleTimeString(locale, {
        hour: "2-digit",
        minute: "2-digit",
      })
    case "hour":
      return d.toLocaleString(locale, {
        hour: "2-digit",
        minute: "2-digit",
        weekday,
      })
    case "day":
      return d.toLocaleDateString(locale, { day: "numeric", month, weekday })
    case "week": {
      const day = d.toLocaleDateString(locale, { day: "numeric", month })
      return long
        ? t({ id: "stats.week", defaultMessage: "Week of {day}" }, { day })
        : day
    }
    case "month":
      return d.toLocaleDateString(locale, {
        month,
        year: long ? "numeric" : "2-digit",
      })
  }
}

test("one formatter names the points of a chart as one for each point would", async (c) => {
  const zone = process.env.TZ
  Object.assign(globalThis, { document: { documentElement: {} } })
  c.after(() => {
    Reflect.deleteProperty(globalThis, "document")
    if (zone === undefined) delete process.env.TZ
    else process.env.TZ = zone
  })
  // Midnights in winter and summer, and the hours around changes of the clock:
  // in Zurich, and in Santiago, where midnight itself is left out.
  const starts = [
    "2026-01-01T00:00:00Z",
    "2026-03-29T00:30:00Z",
    "2026-03-29T01:00:00Z",
    "2026-07-15T22:00:00Z",
    "2026-09-06T03:59:00Z",
    "2026-09-06T04:00:00Z",
    "2026-10-25T00:00:00Z",
    "2026-10-25T01:00:00Z",
  ]
  for (const language of languages) {
    const { default: messages } = (await import(
      `../src/locales/${language.code}.json`,
      { with: { type: "json" } }
    )) as { default: Record<string, string> }
    setLanguage(language, messages)
    // stats.ts takes the language when it loads, so each gets its own copy.
    const { pointLabels } = (await import(
      `../src/lib/stats.ts?${language.code}`
    )) as typeof import("../src/lib/stats.ts")
    for (const tz of ["UTC", "Europe/Zurich", "America/Santiago"]) {
      process.env.TZ = tz
      for (const unit of ["minute", "hour", "day", "week", "month"] as const)
        for (const long of [false, true]) {
          const name = pointLabels(unit, long)
          for (const start of starts)
            assert.equal(
              name(start),
              label(language.intl, new Date(start), unit, long),
              `${language.code} ${tz} ${unit} ${start}`
            )
        }
    }
  }
})
