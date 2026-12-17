import { useEffect, useReducer } from "react"
import { nextSaving, type Saving, type SavingEvent } from "@/machines/saving"
import { post, reason } from "./stats"

// Sends changed settings to the server as they come; onSaved hears each part
// that arrived.
export function useSaving<T>(onSaved: (part: Partial<T>) => void) {
  const [saving, dispatch] = useReducer(
    nextSaving as (now: Saving<T>, event: SavingEvent<T>) => Saving<T>,
    { state: "saved" }
  )
  const sending = saving.state === "saving" ? saving.sending : null

  useEffect(() => {
    if (!sending) return
    // Not stopped when the page closes: the change is on its way.
    post("/api/settings", JSON.stringify(sending)).then(
      () => {
        onSaved(sending)
        dispatch({ type: "done" })
      },
      (e) => dispatch({ type: "failed", message: reason(e) })
    )
    // Only a new part starts a request.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sending])

  return {
    saving,
    change: (part: Partial<T>) => dispatch({ type: "change", part }),
    retry: () => dispatch({ type: "retry" }),
  }
}
