import { describe, expect, test } from "bun:test";
import contract from "../../../openapi.json";
import { type Canton, cantonName, isCanton } from "../i18n/cantons";
import { listed, type MunicipalityCounts, sites } from "./places";

const counted = (stations: number, with5G: number) => ({
  stations,
  technologies: [{ value: "5G" as const, stations: with5G }],
});
const place = (stations: number) => ({
  ...counted(stations, 3),
  operators: [{ value: "salt" as const, ...counted(2, 1) }],
});

describe("the sites of a place", () => {
  test("are all of them, or those of an operator, a technology, or both", () => {
    expect(sites(place(5), undefined, undefined)).toBe(5);
    expect(sites(place(5), "salt", undefined)).toBe(2);
    expect(sites(place(5), undefined, "5G")).toBe(3);
    expect(sites(place(5), "salt", "5G")).toBe(1);
    // Not in the answer: none.
    expect(sites(place(5), "sbb", "5G")).toBe(0);
    expect(sites(place(5), undefined, "2G")).toBe(0);
  });
});

describe("the municipalities listed", () => {
  test("leave out a lake, unless a site stands there", () => {
    const one = (
      name: string,
      kind: MunicipalityCounts["municipalities"][number]["kind"],
      stations: number,
    ) => ({ number: 1, name, kind, ...place(stations) });
    const names = listed({
      municipalities: [
        one("Bern", "municipality", 5),
        one("Rebévelier", "municipality", 0),
        one("Thunersee", "cantonal", 1),
        one("Brienzersee", "cantonal", 0),
      ],
    } as MunicipalityCounts).map(({ name }) => name);
    expect(names).toEqual(["Bern", "Rebévelier", "Thunersee"]);
  });
});

describe("the cantons", () => {
  test("are those of the contract, each with a name in every language", () => {
    const codes = contract.components.schemas.CantonStations.properties.canton
      .enum as Canton[];
    expect(codes).toHaveLength(26);
    for (const code of codes) {
      expect(isCanton(code)).toBe(true);
      for (const locale of ["fr", "de", "it", "en"] as const) {
        expect(cantonName(locale, code)).not.toBe("");
      }
    }
    for (const other of [null, "", "be", "XX", "constructor"]) {
      expect(isCanton(other)).toBe(false);
    }
  });
});
