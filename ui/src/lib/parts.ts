import { t } from "./i18n.ts"

// The parts of the page below the summary, in the order they have until the
// owner chooses another one. Wide ones take the whole width, the others half.
export const parts = [
  {
    key: "chart",
    label: t({
      id: "parts.chart",
      defaultMessage: "Chart",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The chart of visitors over time.",
    }),
    wide: true,
  },
  {
    key: "pages",
    label: t({
      id: "parts.pages",
      defaultMessage: "Pages",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The list of the site's pages.",
    }),
    wide: true,
  },
  {
    key: "fields",
    label: t({
      id: "parts.fields",
      defaultMessage: "Custom fields",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The lists of custom fields of pages, such as their author.",
    }),
    wide: true,
  },
  {
    key: "sources",
    label: t({
      id: "parts.sources",
      defaultMessage: "Sources",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The lists of where visitors came from.",
    }),
    wide: true,
  },
  {
    key: "goals",
    label: t({
      id: "parts.goals",
      defaultMessage: "Goals and events",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The panel of goals and events.",
    }),
    wide: false,
  },
  {
    key: "devices",
    label: t({
      id: "parts.devices",
      defaultMessage: "Devices",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The lists of browsers, systems and screen sizes.",
    }),
    wide: false,
  },
  {
    key: "places",
    label: t({
      id: "parts.places",
      defaultMessage: "Map and countries",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The world map and the list of countries.",
    }),
    wide: false,
  },
  {
    key: "times",
    label: t({
      id: "parts.times",
      defaultMessage: "Busiest times",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The panel of the hours and weekdays with the most visitors.",
    }),
    wide: false,
  },
  {
    key: "search",
    label: t({
      id: "parts.search",
      defaultMessage: "Search terms",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The list of search terms from Google Search Console.",
    }),
    wide: false,
  },
  {
    key: "speed",
    label: t({
      id: "parts.speed",
      defaultMessage: "Page speed",
      description:
        "Name of a part of the dashboard, in the settings list where the owner orders them. The panel of how fast pages load.",
    }),
    wide: false,
  },
] as const
export type Part = (typeof parts)[number]
export type PartKey = Part["key"]

// Reads a saved order, such as "pages,chart". It may come from another version:
// unknown parts are left out, and missing ones follow the part they usually do.
export function partsIn(order: string): Part[] {
  const saved = new Set(order.split(","))
  const list = [...saved].flatMap(
    (key) => parts.find((p) => p.key === key) ?? []
  )
  parts.forEach((p, i) => {
    if (!saved.has(p.key))
      list.splice(i && list.indexOf(parts[i - 1]) + 1, 0, p)
  })
  return list
}

// The usual order is saved as nothing, so that it can change with the program.
export function orderOf(list: Part[]) {
  return list.every((p, i) => p === parts[i])
    ? ""
    : list.map((p) => p.key).join(",")
}

export function moved(list: Part[], from: number, to: number) {
  if (to < 0 || to >= list.length) return list
  const next = list.toSpliced(from, 1)
  next.splice(to, 0, list[from])
  return next
}

// The parts the owner left off the dashboard, saved as "speed,search". Names
// from another version do no harm.
export function hiddenIn(hidden = ""): Set<string> {
  return new Set(hidden.split(",").filter(Boolean))
}

// Hides a part, or shows it again. Saved in the usual order of the parts.
export function toggled(hidden: string, key: PartKey) {
  const left = hiddenIn(hidden)
  if (!left.delete(key)) left.add(key)
  return parts
    .filter((p) => left.has(p.key))
    .map((p) => p.key)
    .join(",")
}
