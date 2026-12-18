import { createContext } from "react"
import type { Settings } from "@/machines/session"

// How the owner wants charts drawn: as a line or bars, and whether bars have
// gaps between them.
export const ChartStyle = createContext<{
  style: Settings["chart"]
  gaps: boolean
}>({ style: "line", gaps: false })
