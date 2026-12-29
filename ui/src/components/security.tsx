import { lazy, Suspense, useReducer, type ReactNode } from "react"
import { KeyRoundIcon, PlusIcon, SmartphoneIcon } from "lucide-react"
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
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item"
import { Label } from "@/components/ui/label"
import { Skeleton } from "@/components/ui/skeleton"
import { addPasskey, passkeyObstacle } from "@/lib/passkeys"
import { t } from "@/lib/i18n"
import { dayMonth, post } from "@/lib/stats"
import { useAnswer } from "@/lib/use-answer"
import { useEdit } from "@/lib/use-edit"
import { nextRecovery } from "@/machines/recovery"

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

// The ways to sign in: authenticator codes and passkeys.
export function SignInSettings() {
  const { answer, retry } = useAnswer<Ways>("/api/security")
  const editor = useEdit<Change>({ kind: "codesOn" })
  const [recovery, dispatchRecovery] = useReducer(nextRecovery, {
    state: "hidden",
  })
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
          return dispatchRecovery({
            type: "show",
            codes: (await r.json()).recovery,
          })
        }
        case "newRecovery": {
          const r = await post("/api/codes/recovery", body())
          return dispatchRecovery({
            type: "show",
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
    <div data-state={answer.state}>
      <AnswerPanel
        answer={answer}
        retry={retry}
        loading={t({
          id: "security.loading",
          defaultMessage: "Loading…",
          description:
            "Shown while the ways to sign in, or a new key for the authenticator app, load in the settings.",
        })}
      >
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
            <DialogTitle>
              {t({
                id: "security.saveRecovery",
                defaultMessage: "Save your recovery codes",
                description:
                  "Title of the dialog that shows new recovery codes once.",
              })}
            </DialogTitle>
            <DialogDescription>
              {t(
                {
                  id: "security.saveRecoveryDescription",
                  defaultMessage:
                    "If you lose your phone, each code signs you in once in place of a code from the app. Keep them with your passwords: {product} shows them only this once.",
                  description:
                    "Text of the dialog that shows new recovery codes. product is the program's name, GoCounter.",
                },
                { product: "GoCounter" }
              )}
            </DialogDescription>
          </DialogHeader>
          {recovery.state === "shown" && (
            <div>
              <CopyBlock text={recovery.codes.join("\n")} />
            </div>
          )}
          <DialogFooter>
            <Button onClick={() => dispatchRecovery({ type: "hide" })}>
              {t({
                id: "security.savedThem",
                defaultMessage: "I saved them",
                description:
                  "The only button of the dialog with new recovery codes; closes it.",
              })}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function words(change: Change) {
  switch (change.kind) {
    case "codesOn":
      return {
        title: t({
          id: "security.codesOnTitle",
          defaultMessage: "Turn on authenticator codes",
          description:
            "Title of the dialog that turns on codes from an authenticator app for signing in.",
        }),
        description: t({
          id: "security.codesOnDescription",
          defaultMessage:
            "Scan the QR code with an authenticator app, then enter the code it shows. This signs out your other devices. Passkeys still sign in without a code, so delete any that you do not know.",
          description: "Text of the dialog that turns on authenticator codes.",
        }),
        verb: {
          do: t({
            id: "security.turnOn",
            defaultMessage: "Turn on",
            description:
              "Button that turns on authenticator codes, in the settings and in their dialog.",
          }),
          doing: t({
            id: "security.turningOn",
            defaultMessage: "Turning on…",
            description:
              "The button Turn on while the server turns on authenticator codes.",
          }),
        },
      }
    case "codesOff":
      return {
        title: t({
          id: "security.codesOffTitle",
          defaultMessage: "Turn off authenticator codes",
          description:
            "Title of the dialog that turns off codes from an authenticator app.",
        }),
        description: t({
          id: "security.codesOffDescription",
          defaultMessage:
            "The password alone signs you in again, and the recovery codes stop working.",
          description: "Text of the dialog that turns off authenticator codes.",
        }),
        verb: {
          do: t({
            id: "security.turnOff",
            defaultMessage: "Turn off",
            description:
              "Button that turns off authenticator codes, in the settings and in their dialog.",
          }),
          doing: t({
            id: "security.turningOff",
            defaultMessage: "Turning off…",
            description:
              "The button Turn off while the server turns off authenticator codes.",
          }),
        },
      }
    case "newRecovery":
      return {
        title: t({
          id: "security.newRecovery",
          defaultMessage: "Make new recovery codes",
          description:
            "Title of the dialog that replaces the recovery codes, and the button in the settings that opens it.",
        }),
        description: t({
          id: "security.newRecoveryDescription",
          defaultMessage:
            "Your current recovery codes stop working, and your other devices are signed out.",
          description: "Text of the dialog that makes new recovery codes.",
        }),
        verb: {
          do: t({
            id: "security.newCodes",
            defaultMessage: "Make new codes",
            description: "Button of the dialog that makes new recovery codes.",
          }),
          doing: t({
            id: "security.makingCodes",
            defaultMessage: "Making new codes…",
            description:
              "The button Make new codes while the server makes them.",
          }),
        },
      }
    case "addPasskey":
      return {
        title: t({
          id: "security.addPasskey",
          defaultMessage: "Add a passkey",
          description:
            "Title of the dialog that adds a passkey, and the button in the settings that opens it.",
        }),
        description: t(
          {
            id: "security.addPasskeyDescription",
            defaultMessage:
              "It works at {host} only. Your browser asks where to keep it.",
            description:
              "Text of the dialog that adds a passkey. host is the dashboard's address, such as stats.example.com.",
          },
          { host: location.host }
        ),
        verb: {
          do: t({
            id: "security.continue",
            defaultMessage: "Continue",
            description:
              "Button of the dialog that adds a passkey; the browser then asks for it.",
          }),
          doing: t({
            id: "security.waitingForBrowser",
            defaultMessage: "Waiting for the browser…",
            description:
              "The button Continue while the browser's own passkey dialog is open.",
          }),
        },
      }
    case "removePasskey":
      return {
        title: t({
          id: "security.removeTitle",
          defaultMessage: "Remove this passkey",
          description: "Title of the dialog that removes a passkey.",
        }),
        description: t(
          {
            id: "security.removeDescription",
            defaultMessage:
              "You can no longer sign in with {name}, and this signs out your other devices. Delete it from your browser or password manager too.",
            description:
              "Text of the dialog that removes a passkey. name is where the passkey is kept, such as iCloud Keychain or 1Password.",
          },
          { name: change.passkey.name }
        ),
        verb: {
          do: t({
            id: "security.remove",
            defaultMessage: "Remove",
            description:
              "Button that removes a passkey, in the list of passkeys and in its dialog.",
          }),
          doing: t({
            id: "security.removing",
            defaultMessage: "Removing…",
            description:
              "The button Remove while the server removes the passkey.",
          }),
        },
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
    <div className="grid gap-8">
      <div className="grid gap-3">
        <h3 className="text-sm font-medium">
          {t({
            id: "security.app",
            defaultMessage: "Authenticator app",
            description:
              "Heading in the sign-in settings above the choice of codes from an authenticator app.",
          })}
        </h3>
        <Item variant="outline">
          <ItemMedia variant="icon">
            <SmartphoneIcon />
          </ItemMedia>
          <ItemContent>
            <ItemTitle>
              {ways.codes
                ? t({
                    id: "security.codesOn",
                    defaultMessage: "Codes are on",
                    description:
                      "Title of the authenticator app setting when codes are on.",
                  })
                : t({
                    id: "security.codesOff",
                    defaultMessage: "Codes are off",
                    description:
                      "Title of the authenticator app setting when codes are off.",
                  })}
            </ItemTitle>
            <ItemDescription className="line-clamp-none">
              {ways.codes
                ? t(
                    {
                      id: "security.codesOnHint",
                      defaultMessage:
                        "Signing in takes the password and a code from your app. {recovery, plural, =0 {No recovery codes are left: make new ones.} one {# recovery code is left.} other {# recovery codes are left.}}",
                      description:
                        "Text below “Codes are on” in the sign-in settings. recovery is how many recovery codes are left, such as 8.",
                    },
                    { recovery: ways.recovery }
                  )
                : t({
                    id: "security.codesOffHint",
                    defaultMessage:
                      "With codes on, signing in also takes six digits from an app on your phone.",
                    description:
                      "Text below “Codes are off” in the sign-in settings.",
                  })}
            </ItemDescription>
          </ItemContent>
          <ItemActions>
            {ways.codes ? (
              <>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => onChange({ kind: "newRecovery" })}
                >
                  {t({
                    id: "security.newRecovery",
                    defaultMessage: "Make new recovery codes",
                    description:
                      "Title of the dialog that replaces the recovery codes, and the button in the settings that opens it.",
                  })}
                </Button>
                <Button
                  variant="destructive"
                  size="sm"
                  onClick={() => onChange({ kind: "codesOff" })}
                >
                  {t({
                    id: "security.turnOff",
                    defaultMessage: "Turn off",
                    description:
                      "Button that turns off authenticator codes, in the settings and in their dialog.",
                  })}
                </Button>
              </>
            ) : (
              <Button size="sm" onClick={() => onChange({ kind: "codesOn" })}>
                {t({
                  id: "security.turnOn",
                  defaultMessage: "Turn on",
                  description:
                    "Button that turns on authenticator codes, in the settings and in their dialog.",
                })}
              </Button>
            )}
          </ItemActions>
        </Item>
      </div>

      <div className="grid gap-3">
        <h3 className="text-sm font-medium">
          {t({
            id: "security.passkeys",
            defaultMessage: "Passkeys",
            description:
              "Heading in the sign-in settings above the list of passkeys.",
          })}
        </h3>
        <p className="text-sm text-muted-foreground">
          {!ways.codes && ways.passkeys.length > 0
            ? t({
                id: "security.passkeysPasswordToo",
                defaultMessage:
                  "Sign in with your fingerprint, face or device PIN, without a password or code. The password alone still works too, until you turn on codes.",
                description:
                  "Text below the heading Passkeys in the sign-in settings, when there are passkeys but authenticator codes are off.",
              })
            : t({
                id: "security.passkeysHint",
                defaultMessage:
                  "Sign in with your fingerprint, face or device PIN, without a password or code.",
                description:
                  "Text below the heading Passkeys in the sign-in settings.",
              })}
        </p>
        {ways.passkeys.length > 0 && (
          <ItemGroup className="gap-1">
            {ways.passkeys.map((p) => (
              <Item key={p.id} variant="outline">
                <ItemMedia variant="icon">
                  <KeyRoundIcon />
                </ItemMedia>
                <ItemContent className="min-w-0">
                  <ItemTitle>{p.name}</ItemTitle>
                  <ItemDescription className="line-clamp-none wrap-anywhere">
                    {p.used
                      ? t(
                          {
                            id: "security.passkeyUsed",
                            defaultMessage:
                              "{host}, added {added}, last used {used}",
                            description:
                              "Below the name of a passkey in the list. host is the address it works at, such as stats.example.com; added and used are dates such as 3 Mar.",
                          },
                          {
                            host: new URL(p.origin).host,
                            added: dayMonth(new Date(p.added)),
                            used: dayMonth(new Date(p.used)),
                          }
                        )
                      : t(
                          {
                            id: "security.passkeyAdded",
                            defaultMessage: "{host}, added {added}",
                            description:
                              "Below the name of a passkey in the list. host is the address it works at, such as stats.example.com; added is a date such as 3 Mar.",
                          },
                          {
                            host: new URL(p.origin).host,
                            added: dayMonth(new Date(p.added)),
                          }
                        )}
                  </ItemDescription>
                </ItemContent>
                <ItemActions>
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={t(
                      {
                        id: "security.removeLabel",
                        defaultMessage: "Remove passkey: {name}",
                        description:
                          "Screen-reader label of the Remove button next to a passkey. name is where it is kept, such as iCloud Keychain.",
                      },
                      { name: p.name }
                    )}
                    onClick={() =>
                      onChange({ kind: "removePasskey", passkey: p })
                    }
                  >
                    {t({
                      id: "security.remove",
                      defaultMessage: "Remove",
                      description:
                        "Button that removes a passkey, in the list of passkeys and in its dialog.",
                    })}
                  </Button>
                </ItemActions>
              </Item>
            ))}
          </ItemGroup>
        )}
        {obstacle === null ? (
          <Button
            variant="outline"
            size="sm"
            className="justify-self-start"
            onClick={() => onChange({ kind: "addPasskey" })}
          >
            <PlusIcon />
            {t({
              id: "security.addPasskey",
              defaultMessage: "Add a passkey",
              description:
                "Title of the dialog that adds a passkey, and the button in the settings that opens it.",
            })}
          </Button>
        ) : (
          <p role="note" className="text-sm">
            <Obstacle what={obstacle} />
          </p>
        )}
      </div>
    </div>
  )
}

function Obstacle({
  what,
}: {
  what: NonNullable<ReturnType<typeof passkeyObstacle>>
}) {
  switch (what) {
    case "address": {
      const { hostname, port } = location
      if (hostname !== "127.0.0.1" && hostname !== "[::1]")
        return t({
          id: "security.needNameHttps",
          defaultMessage: "Passkeys need an address with a name and HTTPS.",
          description:
            "Shown in place of the Add a passkey button when the dashboard is opened by a numeric address such as 192.168.1.5.",
        })
      const url = `http://localhost${port && ":" + port}/`
      return t(
        {
          id: "security.needName",
          defaultMessage:
            "Passkeys need an address with a name. Open <link>{url}</link> to add one.",
          description:
            "Shown in place of the Add a passkey button when the dashboard is opened at 127.0.0.1. url is the same page at localhost, such as http://localhost:8080/.",
        },
        {
          url,
          link: (chunks: ReactNode[]) => (
            <a href={url} className="underline underline-offset-4">
              {chunks}
            </a>
          ),
        }
      )
    }
    case "insecure":
      return t({
        id: "security.needHttps",
        defaultMessage: "Passkeys need HTTPS.",
        description:
          "Shown in place of the Add a passkey button when the dashboard is opened without HTTPS.",
      })
    case "browser":
      return t({
        id: "security.oldBrowser",
        defaultMessage: "This browser is too old for passkeys.",
        description:
          "Shown in place of the Add a passkey button when the browser cannot use passkeys.",
      })
  }
}

export const Password = ({ autoFocus }: { autoFocus?: boolean }) => (
  <div className="grid gap-2">
    <Label htmlFor="confirm-password">
      {t({
        id: "security.password",
        defaultMessage: "Password",
        description:
          "Label of the password field in dialogs that change how to sign in.",
      })}
    </Label>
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
    <AnswerPanel
      answer={answer}
      retry={retry}
      loading={t({
        id: "security.loading",
        defaultMessage: "Loading…",
        description:
          "Shown while the ways to sign in, or a new key for the authenticator app, load in the settings.",
      })}
    >
      {({ secret }) => {
        const uri = `otpauth://totp/${encodeURIComponent(`GoCounter:${location.hostname}`)}?${new URLSearchParams({ secret, issuer: "GoCounter" })}`
        return (
          <div className="grid gap-4">
            <input type="hidden" name="secret" value={secret} />
            <div className="grid justify-items-center gap-2">
              <Suspense fallback={<Skeleton className="size-48" />}>
                <QRCode
                  text={uri}
                  label={t({
                    id: "security.qrLabel",
                    defaultMessage: "QR code for the authenticator app",
                    description:
                      "Screen-reader label of the QR code to scan with an authenticator app.",
                  })}
                />
              </Suspense>
              <a
                href={uri}
                className="text-muted-foreground underline underline-offset-4"
              >
                {t({
                  id: "security.openInApp",
                  defaultMessage: "Open in an app on this device",
                  description:
                    "Link below the QR code that opens the key in an authenticator app on the same device.",
                })}
              </a>
            </div>
            <details>
              <summary className="cursor-pointer text-muted-foreground">
                {t({
                  id: "security.typeKey",
                  defaultMessage: "Or type the key",
                  description:
                    "Opens a box below the QR code with the key to type into an authenticator app.",
                })}
              </summary>
              <div className="mt-2">
                <CopyBlock text={secret.match(/.{4}/g)!.join(" ")} />
              </div>
            </details>
            <Password />
            <CodeInput
              label={t({
                id: "security.codeFromApp",
                defaultMessage: "Code from the app",
                description:
                  "Label of the field for the code the authenticator app shows, when turning codes on.",
              })}
            />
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
