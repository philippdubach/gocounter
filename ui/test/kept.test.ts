import assert from "node:assert/strict"
import test from "node:test"
import { forget, get, getKept, HTTPError } from "../src/lib/stats.ts"

// A server with one answer per address. It tells what it was sent.
function serve(answers: Record<string, { tag?: string; data: unknown }>) {
  const asked: string[] = []
  globalThis.fetch = async (url, init) => {
    const tag = new Headers(init?.headers).get("If-None-Match")
    asked.push(`${url} ${tag} ${init?.cache}`)
    const a = answers[String(url)]
    if (!a) return new Response("Sign in first.", { status: 401 })
    if (a.tag && a.tag === tag) return new Response(null, { status: 304 })
    return Response.json(a.data, { headers: a.tag ? { ETag: a.tag } : {} })
  }
  return asked
}

test("an answer that did not change comes from memory", async () => {
  forget()
  const answers: Parameters<typeof serve>[0] = { a: { tag: "1", data: [1] } }
  const asked = serve(answers)
  const first = await getKept("a")
  assert.equal(await getKept("a"), first)
  answers.a = { tag: "2", data: [2] }
  assert.deepEqual(await getKept("a"), [2])
  assert.deepEqual(asked, ["a null no-store", "a 1 no-store", "a 1 no-store"])
})

test("only the last address is kept, and only with a tag", async () => {
  forget()
  const asked = serve({ a: { tag: "1", data: 1 }, b: { data: 2 } })
  for (const url of ["a", "b", "b", "a"]) await getKept(url)
  assert.ok(asked.every((a) => a.includes(" null ")))
})

test("nothing is kept after signing out", async () => {
  forget()
  const answers = serve({ a: { tag: "1", data: 1 } })
  await getKept("a")
  const late = getKept("a")
  forget()
  await late // It was asked before, and may not bring the answer back.
  await getKept("a")
  assert.deepEqual(answers.at(-1), "a null no-store")

  // Refused, whatever was asked: the sign-in ended elsewhere.
  await assert.rejects(get("private"), HTTPError)
  await getKept("a")
  assert.deepEqual(answers.at(-1), "a null no-store")
})
