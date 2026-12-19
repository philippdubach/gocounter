import { useEffect, useReducer, useRef } from "react"
import { CheckIcon, CopyIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { t } from "@/lib/i18n"
import { nextCopy } from "@/machines/copy"

// Text to take elsewhere, with a button that copies it.
export function CopyBlock({ text }: { text: string }) {
  const [copy, dispatch] = useReducer(nextCopy, { state: "idle" })
  const codeRef = useRef<HTMLElement>(null)
  useEffect(() => {
    if (copy.state !== "copied") return
    const timer = setTimeout(() => dispatch({ type: "reset" }), 2000)
    return () => clearTimeout(timer)
  }, [copy.state])
  async function copyText() {
    try {
      // Browsers only offer this over HTTPS and on localhost.
      await navigator.clipboard.writeText(text)
      dispatch({ type: "copied" })
    } catch {
      getSelection()?.selectAllChildren(codeRef.current!)
      dispatch({ type: "failed" })
    }
  }
  return (
    <>
      <div className="flex items-start gap-2 rounded-lg bg-muted p-2 ps-4">
        <code
          ref={codeRef}
          className="min-w-0 flex-1 py-1.5 font-mono text-[0.8125rem] break-words whitespace-pre-wrap"
        >
          {text}
        </code>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          data-state={copy.state}
          onClick={copyText}
        >
          {copy.state === "copied" ? <CheckIcon /> : <CopyIcon />}
          {copy.state === "copied"
            ? t({
                id: "copyBlock.copied",
                defaultMessage: "Copied",
                description:
                  "Button beside a block of code, for two seconds after it copied the code.",
              })
            : t({
                id: "copyBlock.copy",
                defaultMessage: "Copy",
                description:
                  "Button beside a block of code that copies it to the clipboard.",
              })}
        </Button>
      </div>
      <p role="status" className="mt-2 text-sm empty:hidden">
        {copy.state === "failed" &&
          t({
            id: "copyBlock.failed",
            defaultMessage:
              "The browser blocked copying. The text is selected; copy it with your keyboard or the context menu.",
            description:
              "Line under a block of code when the Copy button could not copy it.",
          })}
      </p>
    </>
  )
}
