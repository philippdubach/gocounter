import { t } from "./i18n.ts"
import { post, Told } from "./stats"

// Asks the browser for passkeys. The server makes the questions and checks the
// answers; nothing is decided here.

// Why this browser or address cannot have passkeys, or null if it can.
export function passkeyObstacle(): "address" | "insecure" | "browser" | null {
  const { hostname } = location
  if (/^[\d.]+$/.test(hostname) || hostname.startsWith("[")) return "address"
  if (!isSecureContext) return "insecure"
  const there =
    "PublicKeyCredential" in window &&
    "parseCreationOptionsFromJSON" in PublicKeyCredential
  return there ? null : "browser"
}

// What went wrong in the browser's own dialog.
function told(e: unknown) {
  const name = e instanceof DOMException ? e.name : ""
  if (name === "InvalidStateError")
    return new Told(
      t(
        {
          id: "passkeys.already",
          defaultMessage: "This device already has a passkey for {product}.",
          description:
            "Error in the dialog that adds a passkey. product is the program's name, GoCounter.",
        },
        { product: "GoCounter" }
      )
    )
  if (name === "NotAllowedError" || name === "AbortError")
    return new Told(
      t({
        id: "passkeys.notUsed",
        defaultMessage: "No passkey was used. Try again.",
        description:
          "Error below the sign-in form or in the dialog that adds a passkey, when the person closed the browser's passkey dialog.",
      })
    )
  return new Told(
    t({
      id: "passkeys.failed",
      defaultMessage: "The browser could not use a passkey here.",
      description:
        "Error below the sign-in form or in the dialog that adds a passkey, when the browser's passkey dialog failed.",
    })
  )
}

async function ask(make: () => Promise<Credential | null>) {
  let made: Credential | null
  try {
    made = await make()
  } catch (e) {
    throw told(e)
  }
  if (!made)
    throw new Told(
      t({
        id: "passkeys.notUsed",
        defaultMessage: "No passkey was used. Try again.",
        description:
          "Error below the sign-in form or in the dialog that adds a passkey, when the person closed the browser's passkey dialog.",
      })
    )
  return JSON.stringify(made) // Calls its toJSON.
}

export async function addPasskey(password: string) {
  const r = await post("/api/passkey/add", JSON.stringify({ password }))
  const { publicKey } = await r.json()
  const answer = await ask(() =>
    navigator.credentials.create({
      publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(publicKey),
    })
  )
  await post("/api/passkey/added", answer)
}

export async function passkeySignIn() {
  const { publicKey } = await (await post("/api/passkey/ask")).json()
  const answer = await ask(() =>
    navigator.credentials.get({
      publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(publicKey),
    })
  )
  await post("/api/passkey/login", answer)
}
