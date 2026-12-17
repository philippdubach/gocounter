import { useState } from "react"
import { ArrowDownIcon, ArrowUpIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemGroup,
  ItemTitle,
} from "@/components/ui/item"
import { t } from "@/lib/i18n"
import { moved, parts, type Part } from "@/lib/parts"

// The order of the page's parts.
export function PartOrder({
  list,
  onChange,
}: {
  list: Part[]
  onChange: (list: Part[]) => void
}) {
  const [said, setSaid] = useState("")
  const usual = list.every((p, i) => p === parts[i])

  function move(from: number, to: number) {
    const next = moved(list, from, to)
    if (next === list) return
    onChange(next)
    setSaid(
      t(
        {
          id: "partOrder.moved",
          defaultMessage: "{part}: now {place} of {count}",
          description:
            "Read by screen readers after a part of the dashboard moved. part is its name, such as Pages; place is its new position, such as 3; count is how many parts there are, such as 10.",
        },
        { part: list[from].label, place: to + 1, count: list.length }
      )
    )
  }

  return (
    <div className="grid gap-3">
      <ItemGroup className="gap-1">
        {list.map((p, i) => (
          <Item key={p.key} variant="outline" size="xs">
            <ItemContent>
              <ItemTitle>{p.label}</ItemTitle>
              <ItemDescription>
                {p.wide
                  ? t({
                      id: "partOrder.fullWidth",
                      defaultMessage: "Full width",
                      description:
                        "Below the name of a part of the dashboard in the list that orders them: it takes the whole width of the page.",
                    })
                  : t({
                      id: "partOrder.halfWidth",
                      defaultMessage: "Half width",
                      description:
                        "Below the name of a part of the dashboard in the list that orders them: it takes half the width of the page.",
                    })}
              </ItemDescription>
            </ItemContent>
            <ItemActions>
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
                  aria-label={
                    way === "up"
                      ? t(
                          {
                            id: "partOrder.moveUp",
                            defaultMessage: "Move up: {part}",
                            description:
                              "Screen-reader label of an arrow button that moves a part of the dashboard one place up. part is its name, such as Pages.",
                          },
                          { part: p.label }
                        )
                      : t(
                          {
                            id: "partOrder.moveDown",
                            defaultMessage: "Move down: {part}",
                            description:
                              "Screen-reader label of an arrow button that moves a part of the dashboard one place down. part is its name, such as Pages.",
                          },
                          { part: p.label }
                        )
                  }
                  aria-disabled={end}
                  className="text-muted-foreground aria-disabled:opacity-30"
                  onClick={() => move(i, to)}
                >
                  {way === "up" ? <ArrowUpIcon /> : <ArrowDownIcon />}
                </Button>
              ))}
            </ItemActions>
          </Item>
        ))}
      </ItemGroup>
      <p role="status" className="sr-only">
        {said}
      </p>
      {!usual && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() => {
            onChange([...parts])
            setSaid(
              t({
                id: "partOrder.usualBack",
                defaultMessage: "The usual order is back",
                description:
                  "Read by screen readers after the owner restored the usual order of the dashboard's parts.",
              })
            )
          }}
        >
          {t({
            id: "partOrder.useUsual",
            defaultMessage: "Use the usual order",
            description:
              "Button below the list of the dashboard's parts that restores their usual order.",
          })}
        </Button>
      )}
    </div>
  )
}
