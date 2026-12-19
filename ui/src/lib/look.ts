import { createContext } from "react"
import type { Settings } from "@/machines/session"

// How the owner wants the dashboard drawn: charts as a line or bars, with or
// without gaps between bars, the column that lists show beside visitors where
// there is room for one only, and the number the list of pages is sorted by.
export const Look = createContext<{
  style: Settings["chart"]
  gaps: boolean
  column: Settings["column"]
  sort: Settings["sort"]
}>({ style: "line", gaps: false, column: "goal", sort: "views" })
