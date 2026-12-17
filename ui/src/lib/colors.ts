import { t } from "./i18n.ts"

// The colour themes of the dashboard; their colours are in src/themes.css.
// Labels are getters, because main.tsx imports this file before the language
// has loaded.
export const themes = [
  {
    key: "stone",
    get label() {
      return t({
        id: "colors.stone",
        defaultMessage: "Stone",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.stone.description",
        defaultMessage: "Warm greys and a clear blue.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "harbour",
    get label() {
      return t({
        id: "colors.harbour",
        defaultMessage: "Harbour",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.harbour.description",
        defaultMessage: "Cool ink and a deep teal.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "graphite",
    get label() {
      return t({
        id: "colors.graphite",
        defaultMessage: "Graphite",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.graphite.description",
        defaultMessage: "Neutral greys and violet.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "fern",
    get label() {
      return t({
        id: "colors.fern",
        defaultMessage: "Fern",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.fern.description",
        defaultMessage: "Soft paper and forest green.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "slate",
    get label() {
      return t({
        id: "colors.slate",
        defaultMessage: "Slate",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.slate.description",
        defaultMessage: "Blue-grey and warm amber.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "mono",
    get label() {
      return t({
        id: "colors.mono",
        defaultMessage: "Mono",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.mono.description",
        defaultMessage: "Black, white and grey only.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "berry",
    get label() {
      return t({
        id: "colors.berry",
        defaultMessage: "Berry",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t({
        id: "colors.berry.description",
        defaultMessage: "Plum greys and raspberry.",
        description:
          "Short description below the name of a colour theme in the settings.",
      })
    },
  },
  {
    key: "classic",
    get label() {
      return t({
        id: "colors.classic",
        defaultMessage: "Classic",
        description:
          "Name of a colour theme, in the settings next to a sample of its colours.",
      })
    },
    get description() {
      return t(
        {
          id: "colors.classic.description",
          defaultMessage: "{product}'s colours and its font, {font}.",
          description:
            "Short description below the name of a colour theme in the settings. product is GoatCounter, the program this theme copies; font is the name of a font, Lato.",
        },
        { product: "GoatCounter", font: "Lato" }
      )
    },
  },
] as const

export type ThemeKey = (typeof themes)[number]["key"]

// Remembered on this device, so that the sign-in form has the colours too.
const remembered = "gocounter-colors"

export function showTheme(key: ThemeKey) {
  document.documentElement.dataset.theme = key
  try {
    localStorage.setItem(remembered, key)
  } catch {
    // Without storage the sign-in form keeps the usual colours.
  }
}

export function showRememberedTheme() {
  try {
    const key = localStorage.getItem(remembered)
    if (themes.some((t) => t.key === key))
      document.documentElement.dataset.theme = key!
  } catch {
    // As above.
  }
}

// The icons take the theme's chart colour, from files in public/icons: the
// tab icon also in dark mode, the home-screen icon in light mode only, as iOS
// keeps it once added. Files, because the server allows no data: images.
export function iconsFollowTheme() {
  const root = document.documentElement
  const draw = () => {
    const key = root.dataset.theme ?? "stone"
    const mode = root.classList.contains("dark") ? "dark" : "light"
    setLink("icon", `/icons/${key}-${mode}.svg`)
    setLink(
      "apple-touch-icon",
      key === "stone" ? "/apple-touch-icon.png" : `/icons/${key}.png`
    )
  }
  draw()
  new MutationObserver(draw).observe(root, {
    attributes: true,
    attributeFilter: ["class", "data-theme"],
  })
}

function setLink(rel: string, href: string) {
  const link = document.querySelector<HTMLLinkElement>(`link[rel="${rel}"]`)
  if (link && link.getAttribute("href") !== href) link.href = href
}
