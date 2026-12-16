import type { FormEvent } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import type { Session } from "@/machines/session"

export function Login({
  session,
  onSubmit,
  onBack,
}: {
  session: Extract<Session, { state: "signedOut" | "signingIn" | "rejected" }>
  onSubmit: (password: string) => void
  onBack: () => void
}) {
  const busy = session.state === "signingIn"
  const error = session.state === "rejected" ? session.message : ""

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!busy) onSubmit(String(new FormData(e.currentTarget).get("password")))
  }

  return (
    <main
      data-state={session.state}
      className="mx-auto flex min-h-svh max-w-xs flex-col justify-center px-4 pb-24"
    >
      <img src="/icon.svg" alt="" className="mb-5 size-9" />
      <h1 className="mb-6 text-xl font-semibold tracking-tight">
        Sign in to GoCounter
      </h1>
      <form onSubmit={submit} className="grid gap-2">
        <Label htmlFor="password">Password</Label>
        <Input
          id="password"
          name="password"
          type="password"
          autoComplete="current-password"
          required
          autoFocus
          aria-invalid={!!error}
          aria-describedby="login-error"
          className="h-9"
        />
        <Button type="submit" size="lg" disabled={busy} className="mt-2">
          {busy ? "Signing in…" : "Sign in"}
        </Button>
        {session.guest && (
          <Button
            type="button"
            variant="ghost"
            size="lg"
            disabled={busy}
            onClick={onBack}
          >
            Back to the statistics
          </Button>
        )}
        <p
          id="login-error"
          role="alert"
          className="min-h-5 text-sm text-destructive"
        >
          {error}
        </p>
      </form>
    </main>
  )
}
