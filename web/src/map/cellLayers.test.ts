import { describe, expect, test } from "bun:test";
import {
  beamImage,
  cellFilter,
  isApproximate,
  positionFilter,
  sectorDistance,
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

describe("isApproximate", () => {
  const both = readFilters(new URLSearchParams("band=3600&technology=5G"));

  test("only when a band and a technology are both filtered, below zoom 12", () => {
    expect(isApproximate(both, 10)).toBe(true);
    expect(isApproximate(both, 11.9)).toBe(true);
    expect(isApproximate(both, 12)).toBe(false);
    expect(isApproximate(both, 14)).toBe(false);
    // No cells below zoom 6: nothing to say.
    expect(isApproximate(both, 5)).toBe(false);
    expect(
      isApproximate(readFilters(new URLSearchParams("band=3600")), 8),
    ).toBe(false);
    expect(
      isApproximate(readFilters(new URLSearchParams("technology=5G")), 8),
    ).toBe(false);
  });
});

describe("beamImage", () => {
  test("is a sector pointing up from the image's centre", () => {
    const { width, height, data } = beamImage();
    expect(width).toBe(height);
    const alpha = (column: number, row: number) =>
      data[(row * width + column) * 4 + 3] ?? 0;
    const centre = width / 2;
    // Inside, along the axis, above the apex: past the edge's 0.75.
    expect(alpha(centre, centre - 20)).toBeGreaterThan(0.75 * 255);
    // Below the apex and to its sides: outside.
    expect(alpha(centre, centre + 20)).toBeLessThan(0.75 * 255);
    expect(alpha(centre + 20, centre - 5)).toBeLessThan(0.75 * 255);
    // The same on either side of the axis.
    expect(alpha(centre - 4, centre - 30)).toBe(alpha(centre + 3, centre - 30));
    // Only the alpha is written: the colour comes from the style.
    expect(data[0]).toBe(0);
  });

  test("measures the distance to the sector", () => {
    const sin = Math.sin(Math.PI / 6);
    const cos = Math.cos(Math.PI / 6);
    // Inside, on the axis: the nearest edge is a side, 5 sin 30° away.
    expect(sectorDistance(0, 5, sin, cos, 10)).toBeCloseTo(-2.5, 5);
    expect(sectorDistance(0, 12, sin, cos, 10)).toBeCloseTo(2, 5);
    expect(sectorDistance(0, -3, sin, cos, 10)).toBeCloseTo(3, 5);
  });
});
