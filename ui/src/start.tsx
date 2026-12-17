import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import App from "./App.tsx"
import { Boundary } from "@/components/failure"
import { t } from "@/lib/i18n"
import { TooltipProvider } from "@/components/ui/tooltip"
import { ThemeProvider } from "@/components/theme-provider.tsx"

export function start() {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <ThemeProvider>
        <TooltipProvider>
          <Boundary
            message={t({
              id: "failure.dashboard",
              defaultMessage: "The dashboard could not be shown.",
              description:
                "Shown when the dashboard broke while drawing; the button below loads the page again.",
            })}
          >
            <App />
          </Boundary>
        </TooltipProvider>
      </ThemeProvider>
    </StrictMode>
  )
}
