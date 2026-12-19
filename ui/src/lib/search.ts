// How the search boxes match what is typed. Every word typed has to appear in
// an item's names, in any order, so letters spread over a long title match
// nothing. Case and accents do not count: "zurich" finds Zürich. The server
// matches "Pages containing" the same way.
//
// The best match comes first: the whole text as a name, then a name that
// begins with it, then the text at the start of a word, each word at the start
// of a word, and last text inside a word. An item's first name counts more
// than the next, so a title beats an address. The name of the item's group
// counts least, and only where its words start: "coun" lists every country,
// but the o inside "Country" does not.

// Text without case or accents, for comparing.
export const fold = (text: string) =>
  text.normalize("NFD").replace(/\p{M}/gu, "").normalize("NFC").toLowerCase()

const wordsOf = (text: string) => text.split(/\s+/).filter(Boolean)

// Where text is in a name: 2 at the start of a word, 1 only inside words, 0
// not at all. A word starts after anything that is not a letter or digit.
function found(name: string, text: string) {
  let inside = 0
  for (let i = name.indexOf(text); i >= 0; i = name.indexOf(text, i + 1)) {
    if (i === 0 || !/[\p{L}\p{N}]/u.test(name[i - 1])) return 2
    inside = 1
  }
  return inside
}

// How well names match the typed text, 0 if not at all. The first name is the
// one the item shows; group is the name of the group it is in.
export function rank(
  search: string,
  names: readonly string[],
  group = ""
): number {
  const words = wordsOf(fold(search))
  if (!words.length) return 1
  const text = words.join(" ")
  const folded = names.map(fold)
  let best = 0
  folded.forEach((name, i) => {
    const whole = found(name, text)
    const each = words.map((w) => found(name, w))
    const score =
      name === text
        ? 6
        : name.startsWith(text)
          ? 5
          : whole === 2
            ? 4
            : each.every((f) => f === 2)
              ? 3
              : whole
                ? 2
                : each.every((f) => f > 0)
                  ? 1
                  : 0
    best = Math.max(best, score / (1 + i / 4))
  })
  if (best) return best
  // Each word is in one of the names, or starts a word of the group's name.
  const head = fold(group)
  const each = (w: string) =>
    folded.some((name) => found(name, w)) || found(head, w) === 2
  return words.every(each) ? 0.5 : 0
}

// The items that match, best first; those that match equally keep their order.
export function ranked<T>(
  search: string,
  items: readonly T[],
  names: (item: T) => readonly string[],
  group = ""
): { item: T; score: number }[] {
  return items
    .map((item, i) => ({ item, i, score: rank(search, names(item), group) }))
    .filter((m) => m.score > 0)
    .sort((a, b) => b.score - a.score || a.i - b.i)
    .map(({ item, score }) => ({ item, score }))
}
