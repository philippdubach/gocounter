import type { FormEvent } from "react"
import { KeyRoundIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { passkeyObstacle } from "@/lib/passkeys"
import { useAnswer } from "@/lib/use-answer"
import { inCodeStep, type SigningIn } from "@/machines/session"

const origin = new URLSearchParams({ origin: location.origin })

export function Login({
  session,
  onSubmit,
  onPasskey,
  onBack,
}: {
  session: SigningIn
  onSubmit: (password: string, code: string) => void
  onPasskey: () => void
  onBack: () => void
}) {
  const busy = session.state === "signingIn" || session.state === "checkingCode"
  const error = "message" in session ? session.message : ""
  const codeStep = inCodeStep(session)
  // Without an answer the form only lacks the passkey button.
  const { answer } = useAnswer<{ passkey: boolean }>(
    passkeyObstacle() === null ? "/api/signin?" + origin : null
  )
  const passkey = answer.state === "shown" && answer.data.passkey

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = new FormData(e.currentTarget)
    if (!busy)
      onSubmit(String(form.get("password")), String(form.get("code") ?? ""))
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
        {/* Stays in the form in the second step, because both go together. */}
        <div className="grid gap-2" hidden={codeStep}>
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
        </div>
        {codeStep && (
          <>
            <Label htmlFor="code">Code</Label>
            <Input
              id="code"
              name="code"
              autoComplete="one-time-code"
              autoCapitalize="characters"
              spellCheck={false}
              required
              autoFocus
              aria-invalid={!!error}
              aria-describedby="code-hint login-error"
              className="h-9 tabular-nums"
            />
            <p id="code-hint" className="text-sm text-muted-foreground">
              Six digits from your authenticator app, or a recovery code.
            </p>
          </>
        )}
        <Button type="submit" size="lg" disabled={busy} className="mt-2">
          {busy ? "Signing in…" : "Sign in"}
        </Button>
        {passkey && (
          <Button
            type="button"
            variant="outline"
            size="lg"
            disabled={busy}
            onClick={onPasskey}
          >
            <KeyRoundIcon />
            Use a passkey
          </Button>
        )}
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
