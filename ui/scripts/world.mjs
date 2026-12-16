// Draws the world map of the dashboard once, so that the page needs no map
// library. Only needed to change the map. In an empty folder:
//
//   npm init -y && npm install world-atlas@2 i18n-iso-countries@7 d3-geo@3 topojson-client@3
//   cp …/ui/scripts/world.mjs . && node world.mjs > …/ui/src/assets/world.json
//
// Shapes: Natural Earth (public domain), packed by world-atlas (ISC).
import { createRequire } from "node:module"
import { geoArea, geoEqualEarth, geoPath } from "d3-geo"
import { feature } from "topojson-client"

const require = createRequire(import.meta.url)
const codes = require("i18n-iso-countries")
const load = (size) => {
  const world = require(`world-atlas/countries-${size}.json`)
  return feature(world, world.objects.countries).features
}
const code = (f) =>
  f.properties.name === "Kosovo" ? "XK" : codes.numericToAlpha2(f.id)

const width = 640
const coarse = load("110m").filter((f) => f.properties.name !== "Antarctica")
const projection = geoEqualEarth().fitWidth(width, {
  type: "FeatureCollection",
  features: coarse,
})
const path = geoPath(projection).digits(1)
const [[, top], [, bottom]] = path.bounds({
  type: "FeatureCollection",
  features: coarse,
})
projection.translate([
  projection.translate()[0],
  projection.translate()[1] - top,
])

// Countries without a code of their own are drawn, but cannot have visitors.
const shapes = coarse.map((f) => [code(f) ?? "", path(f)])
// Those too small for the coarse map, such as Singapore, become dots.
const drawn = new Set(shapes.map(([c]) => c))
const dots = load("50m")
  .filter((f) => code(f) && !drawn.has(code(f)) && code(f) !== "AQ")
  .sort((a, b) => geoArea(b) - geoArea(a))
  .map((f) => [code(f), ...path.centroid(f).map((n) => +n.toFixed(1))])

console.log(
  JSON.stringify({ width, height: Math.ceil(bottom - top), shapes, dots })
)
