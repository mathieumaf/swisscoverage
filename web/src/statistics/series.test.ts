import { describe, expect, test } from "bun:test";
import {
  type CountHistory,
  operatorSeries,
  sinceFirst,
  stepPath,
  technologySeries,
  ticks,
} from "./series";

const technologies = (g4: number, g5: number) => [
  { value: "4G" as const, stations: g4 },
  { value: "5G" as const, stations: g5 },
];
const history: CountHistory = {
  attribution: "Source: Federal Office of Communications OFCOM",
  snapshots: [
    { stations: 5, technologies: technologies(5, 2), salt: 3, g5: 1 },
    { stations: 6, technologies: technologies(6, 4), salt: 4, g5: 3 },
  ].map(({ salt, g5, ...counts }, index) => ({
    ...counts,
    snapshot: {
      publishedAt: `2026-11-2${3 + index}T22:01:35Z`,
      sha256: "0".repeat(64),
      sites: counts.stations,
    },
    operators: [
      { value: "swisscom", stations: 2, technologies: technologies(2, 1) },
      { value: "salt", stations: salt, technologies: technologies(salt, g5) },
    ],
  })),
};
const of = (series: { key: string; values: number[] }[], key: string) =>
  series.find((line) => line.key === key)?.values;

describe("the series of the charts", () => {
  test("count each operator's sites, or only those with a technology", () => {
    expect(of(operatorSeries(history), "salt")).toEqual([3, 4]);
    expect(of(operatorSeries(history, "5G"), "salt")).toEqual([1, 3]);
    expect(of(operatorSeries(history, "2G"), "salt")).toEqual([0, 0]);
  });

  test("count each technology's sites, or only an operator's", () => {
    expect(of(technologySeries(history), "5G")).toEqual([2, 4]);
    expect(of(technologySeries(history, "salt"), "5G")).toEqual([1, 3]);
  });

  test("are drawn as changes since the first day", () => {
    expect(sinceFirst([10, 8, 13])).toEqual([0, -2, 3]);
  });
});

describe("the marks of an axis", () => {
  test("hold every value and zero, evenly, in few steps", () => {
    for (const values of [
      [0, -38, 149],
      [-38, -2],
      [1, 7],
      [12_345, 60_000],
      [0, 0],
    ]) {
      const marks = ticks(values);
      expect(marks).toContain(0);
      expect(marks[0]).toBeLessThanOrEqual(Math.min(...values));
      expect(marks.at(-1)).toBeGreaterThanOrEqual(Math.max(...values));
      expect(marks.length).toBeGreaterThan(1);
      expect(marks.length).toBeLessThanOrEqual(7);
      const steps = marks
        .slice(1)
        .map((mark, index) => mark - (marks[index] ?? 0));
      expect(new Set(steps).size).toBe(1);
    }
    expect(ticks([0, -38, 149])).toEqual([-50, 0, 50, 100, 150]);
  });
});

test("a count holds until the next snapshot", () => {
  expect(stepPath([0, 50, 100], [20, 20, 5])).toBe("M0 20H50H100V5");
});
