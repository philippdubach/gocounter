import type { FormEvent } from "react"
import { KeyRoundIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { passkeyObstacle } from "@/lib/passkeys"
import { useAnswer } from "@/lib/use-answer"
import { t } from "@/lib/i18n"
import { openAnswer } from "@/machines/answer"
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
  const passkey = openAnswer(answer)?.passkey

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
        {t(
          {
            id: "login.title",
            defaultMessage: "Sign in to {product}",
            description:
              "Heading of the sign-in form. product is the program's name, GoCounter.",
          },
          { product: "GoCounter" }
        )}
      </h1>
      <form onSubmit={submit} className="grid gap-2">
        {/* Stays in the form in the second step, because both go together. */}
        <div className="grid gap-2" hidden={codeStep}>
          <Label htmlFor="password">
            {t({
              id: "login.password",
              defaultMessage: "Password",
              description: "Label of the password field in the sign-in form.",
            })}
          </Label>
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
            <Label htmlFor="code">
              {t({
                id: "login.code",
                defaultMessage: "Code",
                description:
                  "Label of the field for an authenticator or recovery code, the second step of signing in.",
              })}
            </Label>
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
              {t({
                id: "login.codeHint",
                defaultMessage:
                  "Six digits from your authenticator app, or a recovery code.",
                description:
                  "Hint below the code field in the second step of signing in.",
              })}
            </p>
          </>
        )}
        <Button type="submit" size="lg" disabled={busy} className="mt-2">
          {busy
            ? t({
                id: "login.signingIn",
                defaultMessage: "Signing in…",
                description:
                  "Sign-in button while the server checks the password or code.",
              })
            : t({
                id: "login.signIn",
                defaultMessage: "Sign in",
                description: "Button that sends the sign-in form.",
              })}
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
            {t({
              id: "login.passkey",
              defaultMessage: "Use a passkey",
              description:
                "Button in the sign-in form that signs in with a passkey instead of the password.",
            })}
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
            {t({
              id: "login.back",
              defaultMessage: "Back to the dashboard",
              description:
                "Button in the sign-in form for guests of a public dashboard; closes the form.",
            })}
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
