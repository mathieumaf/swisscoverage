import type { components } from "../api/schema";
import { operators, technologies } from "../map/filters";
import type { Operator, Technology } from "../map/stations";

// What the charts of the page of statistics draw (decision 55), from
// GET /v1/stations/counts/history.

export type CountHistory = components["schemas"]["StationCountHistory"];

// One line of a chart: a number of sites per snapshot, the oldest first.
export interface Series<Key extends string = string> {
  key: Key;
  values: number[];
}

function countOf<Key extends string>(
  rows: readonly { value: Key; stations: number }[],
  key: Key,
): number {
  return rows.find(({ value }) => value === key)?.stations ?? 0;
}

// The sites of each operator, or only those that have a technology.
export function operatorSeries(
  { snapshots }: CountHistory,
  technology?: Technology,
): Series<Operator>[] {
  return operators.map((key) => ({
    key,
    values: snapshots.map((snapshot) =>
      technology === undefined
        ? countOf(snapshot.operators, key)
        : countOf(
            snapshot.operators.find(({ value }) => value === key)
              ?.technologies ?? [],
            technology,
          ),
    ),
  }));
}

// The sites that have each technology, or only those of an operator.
export function technologySeries(
  { snapshots }: CountHistory,
  operator?: Operator,
): Series<Technology>[] {
  return technologies.map((key) => ({
    key,
    values: snapshots.map((snapshot) =>
      countOf(
        operator === undefined
          ? snapshot.technologies
          : (snapshot.operators.find(({ value }) => value === operator)
              ?.technologies ?? []),
        key,
      ),
    ),
  }));
}

// How far each value is from the first.
export function sinceFirst(values: number[]): number[] {
  return values.map((value) => value - (values[0] ?? 0));
}

// The marks of an axis that holds every value and zero: whole numbers, evenly
// spaced by 1, 2 or 5 times a power of ten, six steps at most.
export function ticks(values: number[]): number[] {
  const low = Math.min(0, ...values);
  const high = Math.max(low + 4, ...values);
  let step = 1;
  for (let power = 1; ; power *= 10) {
    const fits = [1, 2, 5].find(
      (factor) => (high - low) / (factor * power) <= 5,
    );
    if (fits !== undefined) {
      step = fits * power;
      break;
    }
  }
  const first = Math.floor(low / step);
  const last = Math.ceil(high / step);
  return Array.from(
    { length: last - first + 1 },
    (_, index) => (first + index) * step,
  );
}

// The line through points given in percent. A count holds until the next
// snapshot, so it goes across, then up or down.
export function stepPath(xs: number[], ys: number[]): string {
  return ys
    .map((y, index) =>
      index === 0
        ? `M${xs[0]} ${y}`
        : `H${xs[index]}${y === ys[index - 1] ? "" : `V${y}`}`,
    )
    .join("");
}
