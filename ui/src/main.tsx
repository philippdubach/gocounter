import "./index.css"
import { iconsFollowTheme, showRememberedTheme } from "@/lib/colors"
import { loadLanguage } from "./load-language"

showRememberedTheme()
iconsFollowTheme()

// The demo answers requests itself. Other builds leave demo.ts out.
const demo =
  import.meta.env.MODE === "demo"
    ? import("./demo").then(({ install }) => install())
    : Promise.resolve()

// The texts first, so that every part of the dashboard is built in them.
Promise.all([loadLanguage(), demo])
  .then(() => import("./start"))
  .then(({ start }) => start())
