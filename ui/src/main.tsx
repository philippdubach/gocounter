import "./index.css"
import { iconsFollowTheme, showRememberedTheme } from "@/lib/colors"
import { loadLanguage } from "./load-language"

showRememberedTheme()
iconsFollowTheme()

// The texts first, so that every part of the dashboard is built in them.
loadLanguage()
  .then(() => import("./start"))
  .then(({ start }) => start())
