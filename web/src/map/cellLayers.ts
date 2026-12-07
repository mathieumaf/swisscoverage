import type { ExpressionSpecification } from "maplibre-gl";
import type { paths } from "../api/schema";
import { bands, type Filters, operators, technologies } from "./filters";
import { type Band, operatorColors } from "./stations";

// What the map of every station draws of the cells, from their vector tiles
// (decision 49): below zoom 12, a point per operator, station code and
// position, in the layer `positions`; from zoom 12, a point per cell, in the
// layer `cells`, drawn as a beam along its azimuth.

// The tiles' path, as the contract writes it: the address of a tile is the
// API's public origin, SWISSCOVERAGE_API_URL, followed by this path. The
// type checker fails if the contract loses it.
const tilePath = "/v1/cells/tiles/{z}/{x}/{y}" satisfies keyof paths;

export function tileUrl(apiUrl: string): string {
  return `${apiUrl}${tilePath}`;
}

// The zooms the API serves tiles for; MapLibre draws those of the last one
// larger beyond it.
export const tileMinZoom = 6;
export const tileMaxZoom = 14;
// From this zoom, the tiles hold a point per cell, and a filter on both a
// band and a technology is exact.
export const cellZoom = 12;

// Where the tiles have cells: Switzerland's LV95 extent, widened by about
// 15 km as the parser keeps the positions near the border. The map asks for
// no tile outside it.
export const tileBounds: [number, number, number, number] = [
  5.7, 45.6, 10.75, 48.0,
];

// One colour per band, from the lowest frequency, which reaches farthest, to
// the highest: a ramp, since the bands are ordered, dark enough to read on
// the light base map with a white outline.
export const bandColors: Record<Band, string> = {
  "700": "#1e3a8a",
  "800": "#4338ca",
  "900": "#7e22ce",
  "1400": "#a21caf",
  "1800": "#be185d",
  "2100": "#dc2626",
  "2600": "#ea580c",
  "3600": "#ca8a04",
};
// A cell whose frequency is in no band, or a band the site does not know yet.
export const noBandColor = "#64748b";

export const bandColor: ExpressionSpecification = [
  "match",
  ["get", "band"],
  ...Object.entries(bandColors).flat(),
  noBandColor,
] as unknown as ExpressionSpecification;

// How long a beam is, relative to the longest: the lower the band, the
// farther it reaches, so the beams of one antenna nest, the highest band
// shortest and on top.
export const bandLength: Record<Band, number> = {
  "700": 1,
  "800": 0.95,
  "900": 0.9,
  "1400": 0.84,
  "1800": 0.78,
  "2100": 0.72,
  "2600": 0.66,
  "3600": 0.6,
};

export const beamLength: ExpressionSpecification = [
  "match",
  ["get", "band"],
  ...Object.entries(bandLength).flat(),
  0.6,
] as unknown as ExpressionSpecification;

// The order beams are drawn in: the higher the band, the later, so the short
// beams stay visible over the long ones.
export const beamOrder: ExpressionSpecification = [
  "match",
  ["get", "band"],
  ...bands.flatMap((band, index) => [band, index]),
  bands.length,
] as unknown as ExpressionSpecification;

export const positionColor: ExpressionSpecification = [
  "match",
  ["get", "operator"],
  ...Object.entries(operatorColors).flat(),
  operatorColors.other,
] as unknown as ExpressionSpecification;

// Whether every value of a vocabulary is kept: it then lets every feature
// through, even one with a value the contract added after this code was
// written, or none.
function full<T>(kept: Set<T>, vocabulary: readonly T[]): boolean {
  return kept.size === vocabulary.length;
}

function sorted<T extends string>(kept: Set<T>, vocabulary: readonly T[]): T[] {
  return vocabulary.filter((value) => kept.has(value));
}

// The filter of the layer `cells`: a cell shows when its operator, its band
// and its technology are kept. A cell without a band or a technology shows
// only while that vocabulary is not filtered.
export function cellFilter(filters: Filters): ExpressionSpecification {
  const conditions: ExpressionSpecification[] = [];
  if (!full(filters.operators, operators)) {
    conditions.push([
      "in",
      ["get", "operator"],
      ["literal", sorted(filters.operators, operators)],
    ]);
  }
  if (!full(filters.technologies, technologies)) {
    conditions.push([
      "in",
      ["coalesce", ["get", "technology"], ""],
      ["literal", sorted(filters.technologies, technologies)],
    ]);
  }
  if (!full(filters.bands, bands)) {
    conditions.push([
      "in",
      ["coalesce", ["get", "band"], ""],
      ["literal", sorted(filters.bands, bands)],
    ]);
  }
  return ["all", ...conditions];
}

// The filter of the layer `positions`: a position shows when its operator is
// kept, at least one of its bands is, and at least one of its technologies
// is. They may be those of two different cells: such a filter is exact from
// zoom 12 only (decision 49).
export function positionFilter(filters: Filters): ExpressionSpecification {
  const conditions: ExpressionSpecification[] = [];
  if (!full(filters.operators, operators)) {
    conditions.push([
      "in",
      ["get", "operator"],
      ["literal", sorted(filters.operators, operators)],
    ]);
  }
  if (!full(filters.technologies, technologies)) {
    conditions.push([
      "any",
      ...sorted(filters.technologies, technologies).map(
        (technology): ExpressionSpecification => [
          "has",
          `technology${technology}`,
        ],
      ),
    ]);
  }
  if (!full(filters.bands, bands)) {
    conditions.push([
      "any",
      ...sorted(filters.bands, bands).map(
        (band): ExpressionSpecification => ["has", `band${band}`],
      ),
    ]);
  }
  return ["all", ...conditions];
}

// Whether the map must say that what it shows of the cells is not exact: a
// band and a technology are both filtered, and the map shows positions.
export function isApproximate(filters: Filters, zoom: number): boolean {
  return (
    zoom >= tileMinZoom &&
    zoom < cellZoom &&
    !full(filters.bands, bands) &&
    !full(filters.technologies, technologies)
  );
}

// The words of the legend for each band the filters keep, with its colour.
export function bandLegend(
  filters: Filters,
): { band: Band; label: string; color: string }[] {
  return sorted(filters.bands, bands).map((band) => ({
    band,
    label: `${band} MHz`,
    color: bandColors[band],
  }));
}

// The image of a beam: a narrow sector whose apex is the image's centre,
// pointing up, so that MapLibre turns it about the cell's position by its
// azimuth. It is a signed distance field, as MapLibre reads an `sdf` image:
// each pixel's alpha says how far it is from the sector's edge, 0.75 on the
// edge, so that one image takes any colour and an outline.
export const beamPixelRatio = 2;
// The sector's radius and the room around it for the outline, in pixels of
// the image.
const beamRadius = 48;
const beamPadding = 8;
// Half the sector's angle.
const beamHalfAngle = (13 * Math.PI) / 180;
// How many pixels of distance make the whole range of the alpha, as in
// MapLibre's own signed distance fields: the edge is at 0.75, and each pixel
// outwards takes 1/8 off.
const fieldRadius = 8;

export function beamImage(): {
  width: number;
  height: number;
  data: Uint8ClampedArray;
} {
  const size = 2 * (beamRadius + beamPadding);
  const data = new Uint8ClampedArray(size * size * 4);
  const centre = size / 2;
  const sin = Math.sin(beamHalfAngle);
  const cos = Math.cos(beamHalfAngle);
  for (let row = 0; row < size; row++) {
    for (let column = 0; column < size; column++) {
      // The pixel's centre, from the apex, up and to either side alike.
      const x = Math.abs(column + 0.5 - centre);
      const y = centre - (row + 0.5);
      const distance = sectorDistance(x, y, sin, cos, beamRadius);
      const alpha = 255 * (0.75 - distance / fieldRadius);
      data[(row * size + column) * 4 + 3] = alpha;
    }
  }
  return { width: size, height: size, data };
}

// The signed distance from a point to a sector of a circle centred on the
// origin, pointing up, of half-angle with this sine and cosine: negative
// inside. After Inigo Quilez's `sdPie`, for x >= 0.
export function sectorDistance(
  x: number,
  y: number,
  sin: number,
  cos: number,
  radius: number,
): number {
  const fromCircle = Math.hypot(x, y) - radius;
  const along = Math.max(0, Math.min(x * sin + y * cos, radius));
  const fromSide = Math.hypot(x - sin * along, y - cos * along);
  const side = Math.sign(cos * x - sin * y);
  return Math.max(fromCircle, fromSide * side);
}
