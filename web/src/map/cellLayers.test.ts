import { describe, expect, test } from "bun:test";
import {
  cellFilter,
  ignoresStationFilters,
  isApproximate,
  keepsStation,
  positionFilter,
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
    case "match": {
      // ["match", input, label or labels, output, ..., fallback]
      const input = evaluate(args[0], properties);
      for (let index = 1; index + 1 < args.length; index += 2) {
        const labels = args[index];
        if (Array.isArray(labels) ? labels.includes(input) : labels === input) {
          return evaluate(args[index + 1], properties);
        }
      }
      return evaluate(args.at(-1), properties);
    }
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

  test("keeps only the cells of the stations shown", () => {
    const filters = readFilters(new URLSearchParams("kind=indoor"));
    const other = { ...swisscom3600, stationId: "2683328_1247916_Other" };
    const filter = cellFilter(filters, [other.stationId]);
    expect(evaluate(filter, other)).toBe(true);
    // A station the filters hide, or one the browser does not know.
    expect(evaluate(filter, swisscom3600)).toBe(false);
    // No station: no type to keep.
    expect(evaluate(filter, sunrise800)).toBe(false);
    expect(evaluate(filter, blank)).toBe(false);
    // Before the stations are known, no cell of a station shows.
    expect(evaluate(cellFilter(filters, []), other)).toBe(false);

    const power = cellFilter(readFilters(new URLSearchParams("power=high")), [
      other.stationId,
    ]);
    expect(evaluate(power, sunrise800)).toBe(false);
    expect(evaluate(power, other)).toBe(true);
  });

  test("keeps the cells without a station while no type or power class is filtered", () => {
    const filter = cellFilter(
      readFilters(new URLSearchParams("operator=sunrise")),
      [],
    );
    expect(evaluate(filter, sunrise800)).toBe(true);
    expect(evaluate(filter, swisscom3600)).toBe(false);
  });

  test("asks nothing of the stations while every one shows", () => {
    expect(cellFilter(allFilters(), [])).toEqual(["all"]);
  });
});

describe("keepsStation", () => {
  test("says what the filter says of a cell's station", () => {
    const shown = new Set(["2683328_1247916_Other"]);
    const other = { ...swisscom3600, stationId: "2683328_1247916_Other" };
    expect(keepsStation(other, shown)).toBe(true);
    expect(keepsStation(swisscom3600, shown)).toBe(false);
    expect(keepsStation(sunrise800, shown)).toBe(true);
    expect(keepsStation(swisscom3600, undefined)).toBe(true);
    expect(keepsStation(swisscom3600, new Set())).toBe(false);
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

describe("positionFilter and the stations' filters", () => {
  test("hides the places without a station while a type or a power class is filtered", () => {
    const hollow = { ...only4G, noStation: "unknown_code" };
    for (const query of ["kind=outdoor", "power=high"]) {
      const filter = positionFilter(readFilters(new URLSearchParams(query)));
      expect(evaluate(filter, hollow)).toBe(false);
      // A place does not name its station: it stays.
      expect(evaluate(filter, only4G)).toBe(true);
    }
    expect(evaluate(positionFilter(allFilters()), hollow)).toBe(true);
  });
});

describe("ignoresStationFilters", () => {
  test("only when a type or a power class is filtered, from zoom 9 to below 12", () => {
    for (const query of ["kind=outdoor,outdoor_low_power", "power=high"]) {
      const filters = readFilters(new URLSearchParams(query));
      expect(ignoresStationFilters(filters, 9)).toBe(true);
      expect(ignoresStationFilters(filters, 11.9)).toBe(true);
      expect(ignoresStationFilters(filters, 12)).toBe(false);
      expect(ignoresStationFilters(filters, 8.9)).toBe(false);
    }
    expect(
      ignoresStationFilters(readFilters(new URLSearchParams("band=3600")), 10),
    ).toBe(false);
    expect(ignoresStationFilters(allFilters(), 10)).toBe(false);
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
