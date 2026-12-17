import { Component, type ReactNode } from "react"
import { Button } from "@/components/ui/button"
import { t } from "@/lib/i18n"

// Something did not load, and how to go on.
export function Failure({
  message,
  retry,
  busy = false,
}: {
  message: string
  retry: () => void
  busy?: boolean
}) {
  return (
    <div
      role="alert"
      className="mx-auto flex max-w-5xl flex-wrap items-center gap-3 py-4 text-sm text-destructive"
    >
      {message}
      <Button variant="outline" size="sm" onClick={retry} disabled={busy}>
        {busy
          ? t({
              id: "failure.retrying",
              defaultMessage: "Trying again…",
              description: "Button label while a failed request is sent again.",
            })
          : t({
              id: "failure.retry",
              defaultMessage: "Try again",
              description: "Button that sends a failed request again.",
            })}
      </Button>
    </div>
  )
}

// Without this, one part that breaks while drawing leaves an empty page. The
// usual cause is a tab left open during an update: it asks for files that the
// new version no longer has, so only loading the page again helps.
export class Boundary extends Component<
  { message: string; children: ReactNode },
  { state: "fine" | "broken" }
> {
  state = { state: "fine" as "fine" | "broken" }
  static getDerivedStateFromError() {
    return { state: "broken" as const }
  }
  render() {
    const { message, children } = this.props
    switch (this.state.state) {
      case "fine":
        return children
      case "broken":
        return (
          <div data-state="broken" className="px-2">
            <Failure message={message} retry={() => location.reload()} />
          </div>
        )
    }
  }
}
