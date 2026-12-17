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
import { t } from "@/lib/i18n"
import type { View } from "@/lib/view"

// Shown until a site's first visit arrives.
export function Setup({ site }: { site: string }) {
  const code = `<script defer src="${location.origin}/script.js" data-site="${site}" data-track="links,downloads,forms"></script>`
  return (
    <div className="max-w-2xl py-8">
      <h1 className="mb-2 text-2xl font-semibold tracking-tight text-balance sm:text-3xl">
        {t(
          {
            id: "noData.setup.heading",
            defaultMessage: "Start counting visits to {site}",
            description:
              "Heading shown until a site has its first visit. site is a domain such as example.com.",
          },
          { site }
        )}
      </h1>
      <p className="mb-5 text-muted-foreground">
        {t({
          id: "noData.setup.addLine",
          defaultMessage:
            "Add this line to the head of every page. The first visit shows up here within a minute.",
          description:
            "Below the heading of a new site, above a line of HTML code to copy. “head” is the HTML element <head>.",
        })}
      </p>
      <CopyBlock text={code} />
      <p className="mt-5 text-sm text-muted-foreground">
        {t(
          {
            id: "noData.setup.import",
            defaultMessage:
              "Have an export from GoatCounter or GoCounter? Stop GoCounter and run <code>{command}</code>",
            description:
              "Below the code to copy for a new site. GoatCounter and GoCounter are product names. command is a shell command such as “gocounter import -site example.com export.zip”; do not translate it.",
          },
          {
            command: `gocounter import -site ${site} export.zip`,
            code: (chunks: ReactNode[]) => (
              <code className="rounded bg-muted px-1 py-0.5 font-mono text-[0.8125rem]">
                {chunks}
              </code>
            ),
          }
        )}
      </p>
    </div>
  )
}

export function NoVisits({ view }: { view: View }) {
  const { period } = view
  const longest = period.kind === "preset" && period.key === "365"
  return (
    <Nothing
      view={view}
      hint={t({
        id: "noData.longerPeriod",
        defaultMessage: "Choose a longer period to see earlier visits.",
        description:
          "Hint below “No visits …” when the chosen period has no visits.",
      })}
    >
      {!longest && (
        <Button variant="outline" onClick={() => view.setPreset("365")}>
          {t({
            id: "noData.showYear",
            defaultMessage: "Show last 12 months",
            description:
              "Button below the hint when a period has no visits; switches to the last 12 months.",
          })}
        </Button>
      )}
    </Nothing>
  )
}

export function NoMatch({ view }: { view: View }) {
  return (
    <Nothing
      view={view}
      hint={t({
        id: "noData.noMatch",
        defaultMessage: "No visit matches all the filters.",
        description:
          "Hint below “No visits …” when the chosen filters leave no visits.",
      })}
    >
      <Button variant="outline" onClick={view.clearFilters}>
        {t({
          id: "noData.clearFilters",
          defaultMessage: "Clear filters",
          description:
            "Button below the hint when the filters leave no visits; removes all filters.",
        })}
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
          {t(
            {
              id: "noData.noVisits",
              defaultMessage: "No visits {period}",
              description:
                "Title of an empty dashboard. period is a phrase such as “in the last 30 days” or “today”.",
            },
            { period: view.period.phrase }
          )}
        </EmptyTitle>
        <EmptyDescription>{hint}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>{children}</EmptyContent>
    </Empty>
  )
}
