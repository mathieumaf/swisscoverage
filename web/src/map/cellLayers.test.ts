import { describe, expect, test } from "bun:test";
import {
  cellFilter,
  clusterMaxZoom,
  isApproximate,
  positionFilter,
  tileMinZoom,
  tileUrl,
} from "./cellLayers";
import { allFilters, readFilters } from "./filters";

// The part of MapLibre's expressions the filters use, evaluated against a
// feature's properties as a tile gives them: a value the tile leaves out is
// absent.
type Properties = Record<string, string | number | boolean>;

function evaluate(expression: unknown, properties: Properties): unknown {
  if (!Array.isArray(expression)) {
    return expression;
  }
  const [operator, ...args] = expression;
  switch (operator) {
    case "all":
      return args.every((arg) => evaluate(arg, properties) === true);
    case "any":
      return args.some((arg) => evaluate(arg, properties) === true);
    case "!":
      return evaluate(args[0], properties) !== true;
    case "has":
      return Object.hasOwn(properties, args[0] as string);
    case "get":
      return properties[args[0] as string] ?? null;
    case "coalesce":
      for (const arg of args) {
        const value = evaluate(arg, properties);
        if (value !== null) {
          return value;
        }
      }
      return null;
    case "literal":
      return args[0];
    case "in":
      return (evaluate(args[1], properties) as unknown[]).includes(
        evaluate(args[0], properties),
      );
    default:
      throw new Error(`Not evaluated here: ${String(operator)}`);
  }
}

// Cells as the layer `cells` holds them (decision 49).
const swisscom3600 = {
  operator: "swisscom",
  band: "3600",
  technology: "5G",
  azimuth: 120,
  stationId: "2600640_1199640_Swisscom BMAO",
};
const sunrise800 = {
  operator: "sunrise",
  band: "800",
  technology: "4G",
  azimuth: 0,
  noStation: "unknown_code",
};
const blank = { operator: "swisscom", azimuth: 40 };

// Places as the layer `positions` holds them: one with a 4G cell in 800 MHz
// and a 5G cell in 3600 MHz.
const mixed = {
  operator: "swisscom",
  cells: 2,
  band800: true,
  band3600: true,
  technology4G: true,
  technology5G: true,
};
const only4G = {
  operator: "sunrise",
  cells: 3,
  band800: true,
  technology4G: true,
};

describe("tileUrl", () => {
  test("is the public origin and the contract's path", () => {
    expect(tileUrl("https://api.swisscoverage.ch")).toBe(
      "https://api.swisscoverage.ch/v1/cells/tiles/{z}/{x}/{y}",
    );
  });
});

describe("cellFilter", () => {
  test("lets every cell through when nothing is filtered", () => {
    const filter = cellFilter(allFilters());
    expect(filter).toEqual(["all"]);
    for (const cell of [swisscom3600, sunrise800, blank]) {
      expect(evaluate(filter, cell)).toBe(true);
    }
  });

  test("keeps the cells of the kept operators, bands and technologies", () => {
    const filters = readFilters(
      new URLSearchParams("operator=swisscom&band=3600"),
    );
    const filter = cellFilter(filters);
    expect(evaluate(filter, swisscom3600)).toBe(true);
    expect(evaluate(filter, sunrise800)).toBe(false);
    // A cell in no band shows only while the bands are not filtered.
    expect(evaluate(filter, blank)).toBe(false);

    const technology = cellFilter(
      readFilters(new URLSearchParams("technology=4G")),
    );
    expect(evaluate(technology, sunrise800)).toBe(true);
    expect(evaluate(technology, swisscom3600)).toBe(false);
    expect(evaluate(technology, blank)).toBe(false);
  });

  test("hides every cell when a vocabulary keeps nothing", () => {
    const filter = cellFilter(readFilters(new URLSearchParams("band=")));
    expect(evaluate(filter, swisscom3600)).toBe(false);
  });
});

describe("positionFilter", () => {
  test("keeps a place with any kept band and any kept technology", () => {
    const filter = positionFilter(
      readFilters(new URLSearchParams("band=800,700&technology=5G")),
    );
    // A 4G cell in 800 MHz and a 5G cell elsewhere: kept, which is why
    // such a filter is exact from zoom 12 only.
    expect(evaluate(filter, mixed)).toBe(true);
    expect(evaluate(filter, only4G)).toBe(false);
  });

  test("keeps the places of the kept operators", () => {
    const filter = positionFilter(
      readFilters(new URLSearchParams("operator=sunrise")),
    );
    expect(evaluate(filter, only4G)).toBe(true);
    expect(evaluate(filter, mixed)).toBe(false);
    expect(evaluate(positionFilter(allFilters()), mixed)).toBe(true);
  });
});

describe("tileMinZoom", () => {
  // MapLibre cannot group the points of vector tiles: the cells show only
  // once the stations' groups end (decision 49), though the API serves
  // tiles from zoom 6.
  test("is the zoom after the stations' groups end", () => {
    expect(clusterMaxZoom).toBe(8);
    expect(tileMinZoom).toBe(clusterMaxZoom + 1);
  });
});

describe("isApproximate", () => {
  const both = readFilters(new URLSearchParams("band=3600&technology=5G"));

  test("only when a band and a technology are both filtered, below zoom 12", () => {
    expect(isApproximate(both, 9)).toBe(true);
    expect(isApproximate(both, 11.9)).toBe(true);
    expect(isApproximate(both, 12)).toBe(false);
    expect(isApproximate(both, 14)).toBe(false);
    // No cells below zoom 9: nothing to say.
    expect(isApproximate(both, 8.9)).toBe(false);
    expect(isApproximate(both, 6)).toBe(false);
    expect(
      isApproximate(readFilters(new URLSearchParams("band=3600")), 10),
    ).toBe(false);
    expect(
      isApproximate(readFilters(new URLSearchParams("technology=5G")), 10),
    ).toBe(false);
  });
});
