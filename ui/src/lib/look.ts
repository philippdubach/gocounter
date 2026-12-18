import { createContext } from "react"
import type { Settings } from "@/machines/session"

// How the owner wants the dashboard drawn: charts as a line or bars, with or
// without gaps between bars, and the column that lists show beside visitors
// where there is room for one only.
export const Look = createContext<{
  style: Settings["chart"]
  gaps: boolean
  column: Settings["column"]
}>({ style: "line", gaps: false, column: "goal" })
