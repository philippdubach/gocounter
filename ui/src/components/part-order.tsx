import { useState } from "react"
import { ArrowDownIcon, ArrowUpIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { moved, orderOf, parts, partsIn } from "@/lib/parts"

// The order of the page's parts, as a field of a form.
export function PartOrder({ name, order }: { name: string; order: string }) {
  const [list, setList] = useState(() => partsIn(order))
  const [said, setSaid] = useState("")
  const value = orderOf(list)

  function move(from: number, to: number) {
    const next = moved(list, from, to)
    if (next === list) return
    setList(next)
    setSaid(`${list[from].label}: now ${to + 1} of ${list.length}`)
  }

  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">Order of the page</legend>
      <input type="hidden" name={name} value={value} />
      <ol>
        {list.map((p, i) => (
          <li key={p.key} className="flex items-center gap-0.5 text-sm">
            <span className="min-w-0 flex-1 truncate">{p.label}</span>
            {/* Not disabled at the ends, because that would lose the focus. */}
            {(
              [
                ["up", i - 1, i === 0],
                ["down", i + 1, i === list.length - 1],
              ] as const
            ).map(([way, to, end]) => (
              <Button
                key={way}
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Move ${way}: ${p.label}`}
                aria-disabled={end}
                className="text-muted-foreground aria-disabled:opacity-30"
                onClick={() => move(i, to)}
              >
                {way === "up" ? <ArrowUpIcon /> : <ArrowDownIcon />}
              </Button>
            ))}
          </li>
        ))}
      </ol>
      <p role="status" className="sr-only">
        {said}
      </p>
      {value !== "" && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="mt-1 -ml-2.5 text-muted-foreground"
          onClick={() => {
            setList([...parts])
            setSaid("The usual order is back")
          }}
        >
          Back to the usual order
        </Button>
      )}
    </fieldset>
  )
}
