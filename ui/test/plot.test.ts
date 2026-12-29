import assert from "node:assert/strict"
import { test } from "node:test"
import {
  areaPath,
  barsPath,
  besidePoint,
  labelsThatFit,
  linePath,
  nearest,
  roundTicks,
} from "../src/lib/plot.ts"

const y = (v: number) => 100 - v

test("the axis has even, round numbers up to the highest value", () => {
  assert.deepEqual(roundTicks(129, 4, true), [0, 45, 90, 135])
  assert.deepEqual(roundTicks(840, 4, true), [0, 300, 600, 900])
  assert.deepEqual(roundTicks(1, 4, true), [0, 1, 2, 3])
  assert.deepEqual(roundTicks(0, 4, true), [0, 1, 2, 3])
  assert.deepEqual(roundTicks(0.9, 4, false), [0, 0.3, 0.6, 0.9])
  for (const count of [4, 5])
    for (let max = 1; max < 3_000_000; max = Math.ceil(max * 1.07)) {
      const ticks = roundTicks(max, count, true)
      const top = ticks.at(-1)!
      assert.equal(ticks.length, count)
      assert.ok(ticks.every(Number.isInteger), `${max}: ${ticks}`)
      assert.ok(top >= max, `${max}: ${ticks}`)
      assert.ok(max < 3 * count || top < max * 1.6, `${max}: ${ticks}`)
    }
})

test("labels keep their distance and stay in the chart", () => {
  const xs = Array.from({ length: 30 }, (_, i) => 10 + i * 20)
  const labels = labelsThatFit(xs, () => 40, 600, 40)
  assert.deepEqual(
    labels.map((l) => l.index),
    [0, 5, 10, 15, 20, 25]
  )
  assert.equal(labels[0].x, 20) // Not half outside.
  assert.deepEqual(
    labelsThatFit([], () => 40, 600, 40),
    []
  )
  assert.deepEqual(
    labelsThatFit([300], () => 40, 600, 40),
    [{ index: 0, x: 300 }]
  )
  // Nothing but the first fits.
  assert.equal(labelsThatFit(xs, () => 590, 600, 40).length, 1)
})

test("a line and its area break where nothing was measured", () => {
  const xs = [0, 10, 20, 30]
  assert.equal(linePath(xs, [1, 2, null, 4], y), "M0,99L10,98M30,96")
  assert.equal(
    areaPath(xs, [1, 2, null, 4], y),
    "M0,100L0,99L10,98L10,100ZM30,100L30,96L30,100Z"
  )
  assert.equal(linePath(xs, [null, null, null, null], y), "")
})

test("joined bars are one outline, and a small one stays visible", () => {
  const xs = [5, 15, 25, 35]
  const joined = (values: (number | null)[], pick?: (i: number) => boolean) =>
    barsPath(xs, values, y, 10, false, 3, pick)
  assert.equal(
    joined([50, 20, 0, 1]),
    "M0,100V50H10V80H20V100M30,100V98H40V100"
  )
  assert.equal(joined([50, null, 20, 0]), "M0,100V50H10V100M20,100V80H30V100")
  // The chosen bar is drawn apart from the others.
  assert.equal(
    joined([50, 20, 30, 0], (i) => i === 1),
    "M10,100V80H20V100"
  )
  assert.equal(
    joined([50, 20, 30, 0], (i) => i !== 1),
    "M0,100V50H10V100M20,100V70H30V100"
  )
})

test("bars with gaps are apart, and few bars are not wide", () => {
  const two = barsPath([100, 300], [50, 20], y, 200, true, 3)
  assert.equal(two.match(/M/g)!.length, 2)
  assert.ok(two.startsWith("M76,100")) // 48 wide around 100.
  // Joined bars of that width stand alone too.
  assert.equal(
    barsPath([100, 300], [50, 20], y, 200, false, 3).match(/M/g)!.length,
    2
  )
})

test("the pointer finds the nearest point", () => {
  assert.equal(nearest([0, 10, 20], 14), 1)
  assert.equal(nearest([0, 10, 20], 16), 2)
  assert.equal(nearest([0, 10, 20], -5), 0)
  assert.equal(nearest([5], 99), 0)
})

test("the tooltip stays in the plot", () => {
  assert.equal(besidePoint(50, 100, 0, 300), 60)
  assert.equal(besidePoint(250, 100, 0, 300), 140) // Before the point.
  assert.equal(besidePoint(50, 280, 0, 300), 0)
  assert.equal(besidePoint(50, 400, 20, 300), 20) // Too large: from the start.
})
