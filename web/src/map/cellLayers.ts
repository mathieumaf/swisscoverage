import type { ExpressionSpecification } from "maplibre-gl";
import type { paths } from "../api/schema";
import {
  bands,
  type Filters,
  isEveryStationShown,
  kinds,
  operators,
  powerClasses,
  technologies,
} from "./filters";
import { operatorColors } from "./stations";

// What the map of every station draws of the cells, from their vector tiles
// (decision 49): below zoom 12, a point per operator, station code and
// position, in the layer `positions`; from zoom 12, a point per cell, in the
// layer `cells`, grouped into directions (src/map/directions.ts).

// The tiles' path, as the contract writes it: the address of a tile is the
// API's public origin, SWISSCOVERAGE_API_URL, followed by this path. The
// type checker fails if the contract loses it.
const tilePath = "/v1/cells/tiles/{z}/{x}/{y}" satisfies keyof paths;

export function tileUrl(apiUrl: string): string {
  return `${apiUrl}${tilePath}`;
}

// The zooms the map asks tiles for. The API serves them from zoom 6, but
// MapLibre cannot group the points of vector tiles as it groups the
// stations: the map loads and draws the cells only from the zoom after the
// stations' groups end, so that the two never show together (decision 49).
// MapLibre draws the tiles of the last zoom larger beyond it.
export const tileMinZoom = 9;
export const tileMaxZoom = 14;
// The stations are grouped up to this zoom; beyond it, each one shows, and
// so do the cells.
export const clusterMaxZoom = tileMinZoom - 1;
// From this zoom, the tiles hold a point per cell, and a filter on both a
// band and a technology is exact.
export const cellZoom = 12;

// Where the tiles have cells: the rectangle of positions the parser accepts
// (E 2,470,000 to 2,850,000, N 1,060,000 to 1,310,000 in LV95, from 5.70° to
// 10.78° E and 45.65° to 47.93° N), rounded outwards. The map asks for no tile
// outside it.
export const tileBounds: [number, number, number, number] = [
  5.65, 45.6, 10.8, 48.0,
];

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

// Whether the filters keep only some types or power classes: those of the
// stations, which their cells follow.
function filtersStations(filters: Filters): boolean {
  return (
    !full(filters.kinds, kinds) || !full(filters.powerClasses, powerClasses)
  );
}

// The filter of the layer `cells`: a cell shows when its operator, its band
// and its technology are kept, and its station shows. A cell without a band
// or a technology shows only while that vocabulary is not filtered. A cell
// without a station has neither type nor power class: it shows only while
// neither is filtered. With `shown`, the identifiers of the stations the
// filters keep, a cell of a station shows only when that station is among
// them, while the filters hide any (`keepsStation` says the same).
export function cellFilter(
  filters: Filters,
  shown?: readonly string[],
): ExpressionSpecification {
  const conditions: ExpressionSpecification[] = [];
  if (filtersStations(filters)) {
    conditions.push(["has", "stationId"]);
  }
  if (shown !== undefined && !isEveryStationShown(filters)) {
    // A `match` finds its label in a table, where `in` would read a list
    // of thousands; it needs one label at least.
    conditions.push([
      "any",
      ["!", ["has", "stationId"]],
      ...(shown.length === 0
        ? []
        : [
            [
              "match",
              ["get", "stationId"],
              shown,
              true,
              false,
            ] as unknown as ExpressionSpecification,
          ]),
    ]);
  }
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

// Whether a cell shows for its station, as `cellFilter` says with `shown`:
// for the cells the browser groups into directions, which MapLibre would
// otherwise read through a filter it compiles again for each tile. `shown`
// is undefined while the filters hide no station.
export function keepsStation(
  properties: Record<string, unknown> | null,
  shown: ReadonlySet<string> | undefined,
): boolean {
  const id = properties?.stationId;
  return shown === undefined || typeof id !== "string" || shown.has(id);
}

// The filter of the layer `positions`: a position shows when its operator is
// kept, at least one of its bands is, and at least one of its technologies
// is. They may be those of two different cells: such a filter is exact from
// zoom 12 only (decision 49). A position does not name its station: one
// without a station hides while a type or a power class is filtered, as its
// cells do; the others stay.
export function positionFilter(filters: Filters): ExpressionSpecification {
  const conditions: ExpressionSpecification[] = [];
  if (filtersStations(filters)) {
    conditions.push(["!", ["has", "noStation"]]);
  }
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

// Whether the map must say that what it shows of the cells does not follow
// the stations' types and power classes: one of them is filtered, and the
// map shows positions, which do not name their station.
export function ignoresStationFilters(filters: Filters, zoom: number): boolean {
  return zoom >= tileMinZoom && zoom < cellZoom && filtersStations(filters);
}
