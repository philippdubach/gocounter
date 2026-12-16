import { useReducer, useState } from "react"
import { nextEdit, type Edit, type EditEvent } from "@/machines/edit"
import { reason } from "./stats"

// Runs an edit dialog. kept holds the last subject, so that the words stay in
// place while the dialog fades out.
export function useEdit<T>(initial: T) {
  const [edit, dispatch] = useReducer(
    nextEdit as (now: Edit<T>, event: EditEvent<T>) => Edit<T>,
    { state: "closed" }
  )
  const [kept, setKept] = useState(initial)
  return {
    edit,
    kept,
    open: (subject: T) => {
      setKept(subject)
      dispatch({ type: "open", subject })
    },
    close: () => dispatch({ type: "close" }),
    // Returns whether it worked.
    run: async (save: () => Promise<unknown>) => {
      if (edit.state === "working") return false
      dispatch({ type: "submit" })
      try {
        await save()
      } catch (e) {
        dispatch({ type: "failed", message: reason(e) })
        return false
      }
      dispatch({ type: "done" })
      return true
    },
  }
}
