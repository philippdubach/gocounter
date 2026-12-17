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

  return (
    <CommandDialog
      open={palette.state === "open"}
      onOpenChange={(open) =>
        setPalette(open ? { state: "open", search: "" } : { state: "closed" })
      }
      title="Search and filter"
      description="Filter by any value, change the period or switch sites"
      className="sm:max-w-lg"
    >
      <Command loop>
        <CommandInput
          value={search}
          onValueChange={(search) => {
            // The input can still report a change while the dialog closes.
            if (palette.state === "open") setPalette({ state: "open", search })
          }}
          placeholder="Filter by page, source, country…"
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
          <CommandGroup heading="Period">
            {presets.map((p) => (
              <CommandItem
                key={p.key}
                value={`period ${p.label}`}
                onSelect={run(() => view.setPreset(p.key))}
              >
                <CalendarIcon />
                {p.label}
              </CommandItem>
            ))}
          </CommandGroup>
          {sites.length > 1 && (
            <CommandGroup heading="Site">
              {sites.map((s) => (
                <CommandItem
                  key={s}
                  value={`site ${s}`}
                  onSelect={run(() => view.setSite(s))}
                >
                  <GlobeIcon />
                  {s}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          <CommandGroup heading="Actions">
            {view.filters.length > 0 && (
              <CommandItem onSelect={run(view.clearFilters)}>
                <FilterXIcon />
                Clear filters
              </CommandItem>
            )}
            <CommandItem
              onSelect={run(() => setTheme(dark ? "light" : "dark"))}
            >
              <SunMoonIcon />
              {dark ? "Use light appearance" : "Use dark appearance"}
            </CommandItem>
            {owner && (
              <CommandItem onSelect={run(() => exportSite(view.site))}>
                <DownloadIcon />
                Export CSV
              </CommandItem>
            )}
            {owner && (
              <CommandItem onSelect={run(onSettings)}>
                <SettingsIcon />
                Settings
              </CommandItem>
            )}
            {owner && (
              <CommandItem
                keywords={["mfa", "2fa", "security", "authenticator"]}
                onSelect={run(onSecurity)}
              >
                <KeyRoundIcon />
                Codes and passkeys
              </CommandItem>
            )}
            <CommandItem onSelect={run(owner ? onSignOut : onSignIn)}>
              {owner ? <LogOutIcon /> : <LogInIcon />}
              {owner ? "Sign out" : "Sign in"}
            </CommandItem>
          </CommandGroup>
          {/* Last, so that Enter takes the best match if there is one. */}
          {text && (
            <CommandGroup heading="All pages" forceMount>
              <CommandItem
                forceMount
                value={`pages containing ${text}`}
                onSelect={run(() => view.setFilter("search", text))}
              >
                <TextSearchIcon />
                <span className="truncate">Pages containing “{text}”</span>
              </CommandItem>
            </CommandGroup>
          )}
        </CommandList>
      </Command>
    </CommandDialog>
  )
}
