// Names the file of one answer in the demo, as demoKey in internal/app/demo.go does.

const day = (d: string) => {
  const [y, m, n] = d.split("-").map(Number)
  return Date.UTC(y, m - 1, n)
}

// The path and the sorted query, with tz left out and from and to as days before
// today. So a demo opened in any time zone finds the answers made in UTC.
export async function demoKey(path: string, q: URLSearchParams, today: string) {
  const pairs: string[] = []
  for (const k of [...new Set(q.keys())].filter((k) => k !== "tz").sort())
    for (let v of q.getAll(k)) {
      if ((k === "from" || k === "to") && /^\d{4}-\d{2}-\d{2}$/.test(v))
        v = String((day(v) - day(today)) / 86_400_000)
      pairs.push(`${k}=${v}`)
    }
  const sum = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(path + "?" + pairs.join("&"))
  )
  return Array.from(new Uint8Array(sum).slice(0, 8), (b) =>
    b.toString(16).padStart(2, "0")
  ).join("")
}
