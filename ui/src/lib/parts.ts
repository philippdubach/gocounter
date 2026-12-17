// The parts of the page below the summary, in the order they have until the
// owner chooses another one. Wide ones take the whole width, the others half.
export const parts = [
  { key: "chart", label: "Chart", wide: true },
  { key: "pages", label: "Pages", wide: true },
  { key: "fields", label: "Custom fields", wide: true },
  { key: "sources", label: "Sources", wide: true },
  { key: "goals", label: "Goals and events", wide: false },
  { key: "devices", label: "Devices", wide: false },
  { key: "places", label: "Map and countries", wide: false },
  { key: "times", label: "Busiest times", wide: false },
  { key: "search", label: "Search terms", wide: false },
  { key: "speed", label: "Page speed", wide: false },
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
