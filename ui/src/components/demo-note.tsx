import type { ReactNode } from "react"
import { t } from "@/lib/i18n"

// Says, below every page of the demo, that its visits are made up.
export function DemoNote() {
  return (
    <p className="mx-auto max-w-5xl px-5 pb-10 text-sm text-muted-foreground sm:px-8.5">
      {t(
        {
          id: "demo.note",
          defaultMessage:
            "This demo shows made-up visits to a blog that does not exist. Settings stay in your browser. <link>GoCounter on GitHub</link>",
          description:
            "Below every page of the demo website. The link opens the project's page on GitHub.",
        },
        {
          link: (chunks: ReactNode[]) => (
            <a
              href="https://github.com/philippdubach/gocounter"
              className="underline underline-offset-4 hover:text-foreground"
            >
              {chunks}
            </a>
          ),
        }
      )}
    </p>
  )
}
