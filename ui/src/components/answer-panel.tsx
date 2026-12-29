import type { ReactNode } from "react"
import { Failure } from "@/components/failure"
import { cn } from "@/lib/utils"
import type { Answer } from "@/machines/answer"

// What a panel shows while its own request loads, changes and fails.
export function AnswerPanel<T>({
  answer,
  retry,
  loading,
  className,
  children,
}: {
  answer: Answer<T>
  retry: () => void
  loading: string
  className?: string // Of the space held while there is no answer.
  children: (data: T) => ReactNode
}) {
  switch (answer.state) {
    case "idle":
    case "loading":
      return (
        <p
          role="status"
          data-state={answer.state}
          className={cn("py-6 text-sm text-muted-foreground", className)}
        >
          {answer.state === "loading" && loading}
        </p>
      )
    case "failed":
      return (
        <div data-state="failed" className={className}>
          <Failure message={answer.message} retry={retry} />
        </div>
      )
    case "shown":
    case "refreshing":
    case "switching":
      return (
        <div
          data-state={answer.state}
          aria-busy={answer.state !== "shown"}
          className={
            answer.state === "switching"
              ? "opacity-50 transition-opacity delay-150"
              : undefined
          }
        >
          {children(answer.data)}
        </div>
      )
  }
}
