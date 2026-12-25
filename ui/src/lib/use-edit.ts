import { useReducer } from "react"
import { nextEdit, type Edit, type EditEvent, type Task } from "@/machines/edit"
import { reason } from "./stats"

// Tells the page that numbers it has seen may be wrong now.
export const edited = "gocounter:edited"

// Runs an edit dialog.
export function useEdit<T>(initial: T) {
  const [edit, dispatch] = useReducer(
    nextEdit as (now: Edit<T>, event: EditEvent<T>) => Edit<T>,
    { state: "closed", subject: initial, opened: 0 }
  )
  return {
    edit,
    open: (subject: T) => dispatch({ type: "open", subject }),
    close: () => dispatch({ type: "close" }),
    // Returns whether it worked.
    run: async (task: Task, save: () => Promise<unknown>) => {
      if (edit.state === "working") return false
      dispatch({ type: "submit", task })
      try {
        await save()
      } catch (e) {
        dispatch({ type: "failed", message: reason(e) })
        return false
      } finally {
        // Also after a failure: the answer may be lost, and the change made.
        dispatchEvent(new Event(edited))
      }
      dispatch({ type: "done" })
      return true
    },
  }
}
