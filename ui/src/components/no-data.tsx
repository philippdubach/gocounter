import type { ReactNode } from "react"
import { CopyBlock } from "@/components/copy-block"
import { Button } from "@/components/ui/button"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty"
import type { View } from "@/lib/view"

// Shown until a site's first visit arrives.
export function Setup({ site }: { site: string }) {
  const code = `<script defer src="${location.origin}/script.js" data-site="${site}" data-track="links,downloads,forms"></script>`
  return (
    <div className="max-w-2xl py-8">
      <h1 className="mb-2 text-2xl font-semibold tracking-tight text-balance sm:text-3xl">
        Start counting visits to {site}
      </h1>
      <p className="mb-5 text-muted-foreground">
        Add this line to the head of every page. The first visit shows up here
        within a minute.
      </p>
      <CopyBlock text={code} />
      <p className="mt-5 text-sm text-muted-foreground">
        Have an export from GoatCounter or GoCounter? Stop GoCounter and run{" "}
        <code className="rounded bg-muted px-1 py-0.5 font-mono text-[0.8125rem]">
          gocounter import -site {site} export.zip
        </code>
      </p>
    </div>
  )
}

export function NoVisits({ view }: { view: View }) {
  const { period } = view
  const longest = period.kind === "preset" && period.key === "365"
  return (
    <Nothing view={view} hint="Choose a longer period to see earlier visits.">
      {!longest && (
        <Button variant="outline" onClick={() => view.setPreset("365")}>
          Show last 12 months
        </Button>
      )}
    </Nothing>
  )
}

export function NoMatch({ view }: { view: View }) {
  return (
    <Nothing view={view} hint="No visit matches all the filters.">
      <Button variant="outline" onClick={view.clearFilters}>
        Clear filters
      </Button>
    </Nothing>
  )
}

function Nothing({
  view,
  hint,
  children,
}: {
  view: View
  hint: string
  children: ReactNode
}) {
  return (
    <Empty className="py-20">
      <EmptyHeader>
        <EmptyTitle className="text-base">
          No visits {view.period.phrase}
        </EmptyTitle>
        <EmptyDescription>{hint}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>{children}</EmptyContent>
    </Empty>
  )
}
