import type { components } from "../api/schema";
import type { Operator, Technology } from "../map/stations";

// What the lists of sites per canton and per municipality show (decision 59),
// from GET /v1/stations/counts/cantons and .../municipalities.

export type CantonCounts = components["schemas"]["CantonCounts"];
export type MunicipalityCounts = components["schemas"]["MunicipalityCounts"];
type Counts = Pick<
  CantonCounts["outside"],
  "stations" | "technologies" | "operators"
>;

// How many sites a place has: all of them, or those of an operator, of a
// technology, or of both.
export function sites(
  place: Counts,
  operator: Operator | undefined,
  technology: Technology | undefined,
): number {
  const of = operator
    ? place.operators.find(({ value }) => value === operator)
    : place;
  return (
    (technology
      ? of?.technologies.find(({ value }) => value === technology)?.stations
      : of?.stations) ?? 0
  );
}

// Municipalities, without the lakes and the forests that belong to none,
// unless a site stands there: the list then adds up to the canton's sites.
export function listed(
  counts: MunicipalityCounts,
): MunicipalityCounts["municipalities"] {
  return counts.municipalities.filter(
    ({ kind, stations }) => kind === "municipality" || stations > 0,
  );
}
