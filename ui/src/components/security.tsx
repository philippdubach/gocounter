import { lazy, Suspense, useState } from "react"
import { AnswerPanel } from "@/components/answer-panel"
import { CopyBlock } from "@/components/copy-block"
import { EditDialog } from "@/components/edit-dialog"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Skeleton } from "@/components/ui/skeleton"
import { addPasskey, passkeyObstacle } from "@/lib/passkeys"
import { dayMonth, post } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import { useEdit } from "@/lib/use-edit"

const QRCode = lazy(() => import("@/components/qr-code"))

type Passkey = {
  id: string
  name: string
  origin: string
  added: string
  used: string | null
}
type Ways = { codes: boolean; recovery: number; passkeys: Passkey[] }

// What the owner can change. Each of them asks for the password.
type Change =
  | { kind: "codesOn" }
  | { kind: "codesOff" }
  | { kind: "newRecovery" }
  | { kind: "addPasskey" }
  | { kind: "removePasskey"; passkey: Passkey }

// Recovery codes can be read once, so this dialog closes only by its button.
type Recovery = { state: "hidden" } | { state: "shown"; codes: string[] }

// The ways to sign in: authenticator codes and passkeys.
export function Security({
  open,
  onClose,
}: {
  open: boolean
  onClose: () => void
}) {
  const { answer, retry } = useAnswer<Ways>(open ? "/api/security" : null)
  const editor = useEdit<Change>({ kind: "codesOn" })
  const [recovery, setRecovery] = useState<Recovery>({ state: "hidden" })
  const change = editor.edit.subject

  async function save(form: FormData) {
    const password = String(form.get("password"))
    const send = async () => {
      const body = (more = {}) => JSON.stringify({ password, ...more })
      switch (change.kind) {
        case "codesOn": {
          const secret = form.get("secret")
          const code = form.get("code")
          const r = await post("/api/codes/on", body({ secret, code }))
          return setRecovery({
            state: "shown",
            codes: (await r.json()).recovery,
          })
        }
        case "newRecovery": {
          const r = await post("/api/codes/recovery", body())
          return setRecovery({
            state: "shown",
            codes: (await r.json()).recovery,
          })
        }
        case "codesOff":
          return post("/api/codes/off", body())
        case "addPasskey":
          return addPasskey(password)
        case "removePasskey": {
          const id = new URLSearchParams({ id: change.passkey.id })
          return post("/api/passkey/delete?" + id, body())
        }
      }
    }
    if (await editor.run("save", send)) retry() // Loads the list again.
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(now) => {
        if (!now) onClose()
      }}
    >
      <DialogContent
        data-state={answer.state}
        className="max-h-[90svh] grid-cols-1 overflow-y-auto sm:max-w-md"
      >
        <DialogHeader>
          <DialogTitle>Codes and passkeys</DialogTitle>
          <DialogDescription>
            Ways to sign in that are safer than a password alone.
          </DialogDescription>
        </DialogHeader>
        <AnswerPanel answer={answer} retry={retry} loading="Loading…">
          {(ways) => <WayList ways={ways} onChange={editor.open} />}
        </AnswerPanel>
        <EditDialog
          edit={editor.edit}
          {...words(change)}
          onClose={editor.close}
          onSave={save}
        >
          {change.kind === "codesOn" ? <AppSetup /> : <Password autoFocus />}
        </EditDialog>
        <Dialog open={recovery.state === "shown"}>
          <DialogContent data-state={recovery.state} showCloseButton={false}>
            <DialogHeader>
              <DialogTitle>Save your recovery codes</DialogTitle>
              <DialogDescription>
                If you lose your phone, each of them signs you in once, in place
                of a code from the app. Keep them where you keep your passwords:
                they are not shown again.
              </DialogDescription>
            </DialogHeader>
            {recovery.state === "shown" && (
              <div>
                <CopyBlock text={recovery.codes.join("\n")} />
              </div>
            )}
            <DialogFooter>
              <Button onClick={() => setRecovery({ state: "hidden" })}>
                I saved them
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </DialogContent>
    </Dialog>
  )
}

function words(change: Change) {
  switch (change.kind) {
    case "codesOn":
      return {
        title: "Turn on authenticator codes",
        description:
          "Scan this with an authenticator app, then enter the code it shows. Other devices are signed out.",
        verb: { do: "Turn on", doing: "Turning on…" },
      }
    case "codesOff":
      return {
        title: "Turn off authenticator codes",
        description:
          "The password alone will sign in again, and the recovery codes stop working.",
        verb: { do: "Turn off", doing: "Turning off…" },
      }
    case "newRecovery":
      return {
        title: "Make new recovery codes",
        description: "The ones you have stop working.",
        verb: { do: "Make new codes", doing: "Making new codes…" },
      }
    case "addPasskey":
      return {
        title: "Add a passkey",
        description: `It works at ${location.host} only. Your browser asks where to keep it.`,
        verb: { do: "Continue", doing: "Waiting for the browser…" },
      }
    case "removePasskey":
      return {
        title: "Remove this passkey",
        description: `${change.passkey.name} can no longer sign in, and other devices are signed out. Delete it in the browser or password manager too.`,
        verb: { do: "Remove", doing: "Removing…" },
      }
  }
}

function WayList({
  ways,
  onChange,
}: {
  ways: Ways
  onChange: (change: Change) => void
}) {
  const obstacle = passkeyObstacle()
  return (
    <div className="grid grid-cols-1 gap-6">
      <section className="grid grid-cols-1 gap-2">
        <h3 className="font-medium">Authenticator codes</h3>
        <p className="text-muted-foreground">
          {ways.codes
            ? `On. The password needs a code from your app. ${left(ways.recovery)}`
            : "Off. With codes on, the password alone is not enough: it also needs six digits from an app on your phone."}
        </p>
        <div className="flex flex-wrap gap-2">
          {ways.codes ? (
            <>
              <Button
                variant="outline"
                size="sm"
                onClick={() => onChange({ kind: "newRecovery" })}
              >
                New recovery codes
              </Button>
              <Button
                variant="destructive"
                size="sm"
                onClick={() => onChange({ kind: "codesOff" })}
              >
                Turn off
              </Button>
            </>
          ) : (
            <Button
              variant="outline"
              size="sm"
              onClick={() => onChange({ kind: "codesOn" })}
            >
              Turn on
            </Button>
          )}
        </div>
      </section>
      <section className="grid grid-cols-1 gap-2">
        <h3 className="font-medium">Passkeys</h3>
        <p className="text-muted-foreground">
          Sign in with your fingerprint, face or device PIN, without password or
          code.
          {!ways.codes &&
            ways.passkeys.length > 0 &&
            " The password alone still works too, until you turn on codes."}
        </p>
        {ways.passkeys.length > 0 && (
          <ul className="grid grid-cols-1 gap-1">
            {ways.passkeys.map((p) => (
              <li key={p.id} className="flex items-center gap-2">
                <div className="min-w-0 flex-1">
                  <div className="truncate">{p.name}</div>
                  <div className="text-xs wrap-anywhere text-muted-foreground">
                    {new URL(p.origin).host}, added{" "}
                    {dayMonth(new Date(p.added))}
                    {p.used && `, last used ${dayMonth(new Date(p.used))}`}
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`Remove passkey: ${p.name}`}
                  onClick={() =>
                    onChange({ kind: "removePasskey", passkey: p })
                  }
                >
                  Remove
                </Button>
              </li>
            ))}
          </ul>
        )}
        {obstacle === null ? (
          <Button
            variant="outline"
            size="sm"
            className="justify-self-start"
            onClick={() => onChange({ kind: "addPasskey" })}
          >
            Add a passkey
          </Button>
        ) : (
          <p role="note">
            <Obstacle what={obstacle} />
          </p>
        )}
      </section>
    </div>
  )
}

const left = (n: number) =>
  n === 0
    ? "No recovery codes are left: make new ones."
    : `${n} recovery ${n === 1 ? "code is" : "codes are"} left.`

function Obstacle({
  what,
}: {
  what: NonNullable<ReturnType<typeof passkeyObstacle>>
}) {
  switch (what) {
    case "address": {
      const { hostname, port } = location
      if (hostname !== "127.0.0.1" && hostname !== "[::1]")
        return "Passkeys need an address with a name and HTTPS."
      const url = `http://localhost${port && ":" + port}/`
      return (
        <>
          Passkeys need an address with a name. Open{" "}
          <a href={url} className="underline underline-offset-4">
            {url}
          </a>{" "}
          to add one.
        </>
      )
    }
    case "insecure":
      return "Passkeys need HTTPS."
    case "browser":
      return "This browser is too old for passkeys."
  }
}

const Password = ({ autoFocus }: { autoFocus?: boolean }) => (
  <div className="grid gap-2">
    <Label htmlFor="confirm-password">Password</Label>
    <Input
      id="confirm-password"
      name="password"
      type="password"
      autoComplete="current-password"
      required
      autoFocus={autoFocus}
    />
  </div>
)

// The server makes a new secret each time this opens, and forgets it unless the
// form comes back with the right code.
function AppSetup() {
  const { answer, retry } = useAnswer<{ secret: string }>("/api/codes/secret")
  return (
    <AnswerPanel answer={answer} retry={retry} loading="Loading…">
      {({ secret }) => {
        const uri = `otpauth://totp/${encodeURIComponent(`GoCounter:${location.hostname}`)}?${new URLSearchParams({ secret, issuer: "GoCounter" })}`
        return (
          <div className="grid gap-4">
            <input type="hidden" name="secret" value={secret} />
            <div className="grid justify-items-center gap-2">
              <Suspense fallback={<Skeleton className="size-48" />}>
                <QRCode text={uri} label="QR code for the authenticator app" />
              </Suspense>
              <a
                href={uri}
                className="text-muted-foreground underline underline-offset-4"
              >
                Open in an app on this device
              </a>
            </div>
            <details>
              <summary className="cursor-pointer text-muted-foreground">
                Or type the key
              </summary>
              <div className="mt-2">
                <CopyBlock text={secret.match(/.{4}/g)!.join(" ")} />
              </div>
            </details>
            <Password />
            <CodeInput label="Code from the app" />
          </div>
        )
      }}
    </AnswerPanel>
  )
}

const CodeInput = ({ label }: { label: string }) => (
  <div className="grid gap-2">
    <Label htmlFor="app-code">{label}</Label>
    <Input
      id="app-code"
      name="code"
      inputMode="numeric"
      autoComplete="one-time-code"
      required
      className="tabular-nums"
    />
  </div>
)
