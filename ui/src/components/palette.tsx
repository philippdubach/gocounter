import { useEffect, useRef, type ReactNode } from "react"
import {
  CalendarIcon,
  DownloadIcon,
  FilterXIcon,
  GlobeIcon,
  KeyRoundIcon,
  LogInIcon,
  LogOutIcon,
  SettingsIcon,
  SunMoonIcon,
  TextSearchIcon,
} from "lucide-react"
import { ChosenInView } from "@/components/chosen-in-view"
import { useTheme } from "@/components/theme-provider"
import {
  Command,
  CommandDialog,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@/components/ui/command"
import { exportSite } from "@/lib/actions"
import { ranked } from "@/lib/search"
import {
  count,
  dimensionKeys,
  fieldsOf,
  filterLabel,
  nameOf,
  pagesBy,
  presets,
  type Stats,
} from "@/lib/stats"
import { t } from "@/lib/i18n"
import type { View } from "@/lib/view"
import type { PaletteEvent, PaletteState } from "@/machines/palette"
import type { Viewer } from "@/machines/session"

// One choice in the search box. Typing finds it by its names, as lib/search.ts
// matches them; the first is the one it shows.
type Choice = {
  id: string
  names: string[]
  icon?: ReactNode
  label: string
  count?: number
  run: () => void
}
type Group = { id: string; heading: string; choices: Choice[] }

// Typing shows at most this many choices of a group, the best first.
const perGroup = 20

export function Palette({
  palette,
  dispatch,
  viewer,
  stats,
  view,
  onSignOut,
  onSignIn,
  onSettings,
  onSecurity,
}: {
  palette: PaletteState
  dispatch: (event: PaletteEvent) => void
  viewer: Viewer
  stats?: Stats
  view: View
  onSignOut: () => void
  onSignIn: () => void
  onSettings: () => void
  onSecurity: () => void
}) {
  const search = palette.state === "open" ? palette.search : ""
  const { theme, setTheme } = useTheme()
  const { owner, sites, settings } = viewer

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== "k" || !(e.metaKey || e.ctrlKey)) return
      e.preventDefault()
      dispatch({ type: "open" })
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [dispatch])

  const run = (fn: () => void) => () => {
    dispatch({ type: "close" })
    fn()
  }
  const dark =
    theme === "dark" ||
    (theme === "system" && matchMedia("(prefers-color-scheme: dark)").matches)

  const text = search.trim()
  const list = useRef<HTMLDivElement>(null)
  // Pages in the order and with the number of the list of pages.
  const sort = settings.sort === "visitors" ? "visitors" : "views"
  // Before typing, show a few suggestions; typing searches every value.
  const dims = text
    ? [...dimensionKeys, ...(stats ? fieldsOf(stats) : [])]
    : (["page", "source"] as const)
  const values = dims.map((dim): Group => {
    const all =
      dim === "page"
        ? pagesBy(stats?.breakdowns.page ?? [], sort)
        : (stats?.breakdowns[dim] ?? [])
    const heading = filterLabel(dim)
    return {
      id: dim,
      heading,
      choices: (text ? all : all.slice(0, 4)).map((r) => {
        const name = nameOf(dim, r.value, view.filters, all)
        return {
          id: `${dim} ${r.value}`,
          names: [...new Set([r.title || name, name, r.value])],
          label: r.title || name,
          count: dim === "page" && sort === "views" ? r.views : r.visitors,
          run: () => view.setFilter(dim, r.value),
        }
      }),
    }
  })

  const periodHeading = t({
    id: "palette.period",
    defaultMessage: "Period",
    description:
      "Heading in the search box above choices such as “Last 7 days”.",
  })
  const siteHeading = t({
    id: "palette.site",
    defaultMessage: "Site",
    description: "Heading in the search box above the domains of other sites.",
  })
  const actionsHeading = t({
    id: "palette.actions",
    defaultMessage: "Actions",
    description:
      "Heading in the search box above commands such as Clear filters and Settings.",
  })
  const action = (
    id: string,
    icon: ReactNode,
    label: string,
    fn: () => void,
    also: string[] = []
  ): Choice => ({
    id: `action ${id}`,
    names: [label, ...also],
    icon,
    label,
    run: fn,
  })
  const actions = [
    view.filters.length > 0 &&
      action(
        "clear",
        <FilterXIcon />,
        t({
          id: "palette.clearFilters",
          defaultMessage: "Clear filters",
          description:
            "Item in the search box that removes every filter from the dashboard.",
        }),
        view.clearFilters
      ),
    action(
      "theme",
      <SunMoonIcon />,
      dark
        ? t({
            id: "palette.useLight",
            defaultMessage: "Use light appearance",
            description:
              "Item in the search box that switches to dark text on a light background.",
          })
        : t({
            id: "palette.useDark",
            defaultMessage: "Use dark appearance",
            description:
              "Item in the search box that switches to light text on a dark background.",
          }),
      () => setTheme(dark ? "light" : "dark")
    ),
    owner &&
      action(
        "export",
        <DownloadIcon />,
        t({
          id: "palette.export",
          defaultMessage: "Export CSV",
          description:
            "Item in the search box that downloads all hits of the site as a CSV file.",
        }),
        () => exportSite(view.site)
      ),
    owner &&
      action(
        "settings",
        <SettingsIcon />,
        t({
          id: "palette.settings",
          defaultMessage: "Settings",
          description: "Item in the search box that opens the settings page.",
        }),
        onSettings
      ),
    owner &&
      action(
        "security",
        <KeyRoundIcon />,
        t({
          id: "palette.signInSettings",
          defaultMessage: "Sign-in settings",
          description:
            "Item in the search box that opens the settings for passwords, authenticator codes and passkeys.",
        }),
        onSecurity,
        ["mfa", "2fa", "security", "authenticator", "codes", "passkeys"]
      ),
    owner
      ? action(
          "signOut",
          <LogOutIcon />,
          t({
            id: "palette.signOut",
            defaultMessage: "Sign out",
            description: "Item in the search box that signs the owner out.",
          }),
          onSignOut
        )
      : action(
          "signIn",
          <LogInIcon />,
          t({
            id: "palette.signIn",
            defaultMessage: "Sign in",
            description:
              "Item in the search box, shown to guests of a public dashboard.",
          }),
          onSignIn
        ),
  ].filter((c) => c !== false)

  const groups: Group[] = [
    ...values,
    {
      id: "period",
      heading: periodHeading,
      choices: presets.map((p) => ({
        id: `period ${p.key}`,
        names: [p.label],
        icon: <CalendarIcon />,
        label: p.label,
        run: () => view.setPreset(p.key),
      })),
    },
    {
      id: "site",
      heading: siteHeading,
      choices:
        sites.length > 1
          ? sites.map((s) => ({
              id: `site ${s}`,
              names: [s],
              icon: <GlobeIcon />,
              label: s,
              run: () => view.setSite(s),
            }))
          : [],
    },
    { id: "actions", heading: actionsHeading, choices: actions },
  ]
  // Typing keeps the choices that match, best first, and puts first the group
  // with the best match.
  const shown = text
    ? groups
        .map((g) => ({
          ...g,
          found: ranked(text, g.choices, (c) => c.names, g.heading),
        }))
        .filter((g) => g.found.length > 0)
        .sort((a, b) => b.found[0].score - a.found[0].score)
        .map((g) => ({
          ...g,
          choices: g.found.slice(0, perGroup).map((m) => m.item),
        }))
    : groups.filter((g) => g.choices.length > 0)

  return (
    <CommandDialog
      open={palette.state === "open"}
      onOpenChange={(open) =>
        dispatch(open ? { type: "open" } : { type: "close" })
      }
      title={t({
        id: "palette.title",
        defaultMessage: "Search and filter",
        description:
          "For screen readers, the name of the search box that filters the dashboard.",
      })}
      description={t({
        id: "palette.description",
        defaultMessage:
          "Filter by any value, change the period or switch sites",
        description: "For screen readers, what the search box can do.",
      })}
      className="sm:max-w-lg"
    >
      {/* The choices come matched and in order, from lib/search.ts. */}
      <Command loop shouldFilter={false} data-state={palette.state}>
        <CommandInput
          value={search}
          onValueChange={(search) => dispatch({ type: "type", search })}
          placeholder={t({
            id: "palette.placeholder",
            defaultMessage: "Filter by page, source, country…",
            description: "Grey hint text in the empty search box.",
          })}
        />
        <ChosenInView list={list} search={text} />
        <CommandList ref={list} className="max-h-[min(24rem,60svh)]">
          {shown.map((g) => (
            <CommandGroup key={g.id} heading={g.heading}>
              {g.choices.map((c) => (
                <CommandItem key={c.id} value={c.id} onSelect={run(c.run)}>
                  {c.icon}
                  <span className="truncate">{c.label}</span>
                  {c.count !== undefined && (
                    <CommandShortcut className="tracking-normal tabular-nums">
                      {count(c.count)}
                    </CommandShortcut>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          ))}
          {/* Last, so that Enter takes the best match if there is one. */}
          {text && (
            <CommandGroup
              heading={t({
                id: "palette.allPages",
                defaultMessage: "All pages",
                description:
                  "Heading in the search box above the item that filters pages by the typed text.",
              })}
            >
              <CommandItem
                value={`pages containing ${text}`}
                onSelect={run(() => view.setFilter("search", text))}
              >
                <TextSearchIcon />
                <span className="truncate">
                  {t(
                    {
                      id: "palette.pagesContaining",
                      defaultMessage: "Pages containing “{text}”",
                      description:
                        "Item in the search box that filters to pages whose address or title contains every typed word, in any order. text is what the person typed, such as blog.",
                    },
                    { text }
                  )}
                </span>
              </CommandItem>
            </CommandGroup>
          )}
        </CommandList>
      </Command>
    </CommandDialog>
  )
}
