import { useEffect } from "react"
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
import {
  count,
  dimensionKeys,
  fieldsOf,
  filterLabel,
  nameOf,
  presets,
  type Stats,
} from "@/lib/stats"
import { t } from "@/lib/i18n"
import type { View } from "@/lib/view"
import type { Viewer } from "@/machines/session"

export type PaletteState =
  { state: "closed" } | { state: "open"; search: string }

export function Palette({
  palette,
  setPalette,
  viewer,
  stats,
  view,
  onSignOut,
  onSignIn,
  onSettings,
  onSecurity,
}: {
  palette: PaletteState
  setPalette: (next: PaletteState) => void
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
  const { owner, sites } = viewer

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key.toLowerCase() !== "k" || !(e.metaKey || e.ctrlKey)) return
      e.preventDefault()
      setPalette({ state: "open", search: "" })
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [setPalette])

  const run = (fn: () => void) => () => {
    setPalette({ state: "closed" })
    fn()
  }
  const dark =
    theme === "dark" ||
    (theme === "system" && matchMedia("(prefers-color-scheme: dark)").matches)

  // Before typing, show a few suggestions; typing searches every value.
  const dims = search
    ? [...dimensionKeys, ...(stats ? fieldsOf(stats) : [])]
    : (["page", "source"] as const)
  const text = search.trim()
  const limit = search ? Infinity : 4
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
  const signInSettings = t({
    id: "palette.signInSettings",
    defaultMessage: "Sign-in settings",
    description:
      "Item in the search box that opens the settings for passwords, authenticator codes and passkeys.",
  })

  return (
    <CommandDialog
      open={palette.state === "open"}
      onOpenChange={(open) =>
        setPalette(open ? { state: "open", search: "" } : { state: "closed" })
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
      <Command loop>
        <CommandInput
          value={search}
          onValueChange={(search) => {
            // The input can still report a change while the dialog closes.
            if (palette.state === "open") setPalette({ state: "open", search })
          }}
          placeholder={t({
            id: "palette.placeholder",
            defaultMessage: "Filter by page, source, country…",
            description: "Grey hint text in the empty search box.",
          })}
        />
        <CommandList className="max-h-[min(24rem,60svh)]">
          {dims.map((dim) => {
            const rows = (stats?.breakdowns[dim] ?? []).slice(0, limit)
            if (!rows.length) return null
            return (
              <CommandGroup key={dim} heading={filterLabel(dim)}>
                {rows.map((r) => {
                  const name = nameOf(dim, r.value, view.filters, rows)
                  return (
                    <CommandItem
                      key={r.value}
                      value={`${dim} ${r.value}`}
                      keywords={[name, r.title ?? "", filterLabel(dim)]}
                      onSelect={run(() => view.setFilter(dim, r.value))}
                    >
                      <span className="truncate">{r.title || name}</span>
                      <CommandShortcut className="tracking-normal tabular-nums">
                        {count(r.visitors)}
                      </CommandShortcut>
                    </CommandItem>
                  )
                })}
              </CommandGroup>
            )
          })}
          <CommandGroup heading={periodHeading}>
            {presets.map((p) => (
              <CommandItem
                key={p.key}
                value={`period ${p.label}`}
                keywords={[periodHeading]}
                onSelect={run(() => view.setPreset(p.key))}
              >
                <CalendarIcon />
                {p.label}
              </CommandItem>
            ))}
          </CommandGroup>
          {sites.length > 1 && (
            <CommandGroup heading={siteHeading}>
              {sites.map((s) => (
                <CommandItem
                  key={s}
                  value={`site ${s}`}
                  keywords={[siteHeading]}
                  onSelect={run(() => view.setSite(s))}
                >
                  <GlobeIcon />
                  {s}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          <CommandGroup
            heading={t({
              id: "palette.actions",
              defaultMessage: "Actions",
              description:
                "Heading in the search box above commands such as Clear filters and Settings.",
            })}
          >
            {view.filters.length > 0 && (
              <CommandItem onSelect={run(view.clearFilters)}>
                <FilterXIcon />
                {t({
                  id: "palette.clearFilters",
                  defaultMessage: "Clear filters",
                  description:
                    "Item in the search box that removes every filter from the dashboard.",
                })}
              </CommandItem>
            )}
            <CommandItem
              onSelect={run(() => setTheme(dark ? "light" : "dark"))}
            >
              <SunMoonIcon />
              {dark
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
                  })}
            </CommandItem>
            {owner && (
              <CommandItem onSelect={run(() => exportSite(view.site))}>
                <DownloadIcon />
                {t({
                  id: "palette.export",
                  defaultMessage: "Export CSV",
                  description:
                    "Item in the search box that downloads all hits of the site as a CSV file.",
                })}
              </CommandItem>
            )}
            {owner && (
              <CommandItem onSelect={run(onSettings)}>
                <SettingsIcon />
                {t({
                  id: "palette.settings",
                  defaultMessage: "Settings",
                  description:
                    "Item in the search box that opens the settings page.",
                })}
              </CommandItem>
            )}
            {owner && (
              <CommandItem
                keywords={[
                  "mfa",
                  "2fa",
                  "security",
                  "authenticator",
                  "codes",
                  "passkeys",
                  signInSettings,
                ]}
                onSelect={run(onSecurity)}
              >
                <KeyRoundIcon />
                {signInSettings}
              </CommandItem>
            )}
            <CommandItem onSelect={run(owner ? onSignOut : onSignIn)}>
              {owner ? <LogOutIcon /> : <LogInIcon />}
              {owner
                ? t({
                    id: "palette.signOut",
                    defaultMessage: "Sign out",
                    description:
                      "Item in the search box that signs the owner out.",
                  })
                : t({
                    id: "palette.signIn",
                    defaultMessage: "Sign in",
                    description:
                      "Item in the search box, shown to guests of a public dashboard.",
                  })}
            </CommandItem>
          </CommandGroup>
          {/* Last, so that Enter takes the best match if there is one. */}
          {text && (
            <CommandGroup
              heading={t({
                id: "palette.allPages",
                defaultMessage: "All pages",
                description:
                  "Heading in the search box above the item that filters pages by the typed text.",
              })}
              forceMount
            >
              <CommandItem
                forceMount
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
                        "Item in the search box that filters to pages whose address or title contains the typed text. text is what the person typed, such as blog.",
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
