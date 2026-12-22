import { describe, expect, test } from "bun:test";
import { expandedAfter, phoneSheet, phoneTop, revealShift } from "./phone";

describe("revealShift", () => {
  const height = 664;

  test("leaves a point that stays visible where it is", () => {
    expect(revealShift(300, height, phoneSheet)).toBe(0);
  });

  test("brings a point the sheet would cover to the middle of the rest", () => {
    const middle = (phoneTop + height - phoneSheet) / 2;
    expect(600 - revealShift(600, height, phoneSheet)).toBe(middle);
  });

  test("brings a point under the search and the filters down", () => {
    expect(revealShift(40, height, phoneSheet)).toBeLessThan(0);
  });

  test("counts the height of the sheet", () => {
    expect(revealShift(400, height, phoneSheet)).toBe(0);
    expect(revealShift(400, height, 400)).toBeGreaterThan(0);
  });
});

test("a short drag leaves the sheet as it was", () => {
  expect(expandedAfter(false, 10)).toBe(false);
  expect(expandedAfter(true, -10)).toBe(true);
  expect(expandedAfter(false, 80)).toBe(true);
  expect(expandedAfter(true, -80)).toBe(false);
});
