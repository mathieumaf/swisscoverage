import { describe, expect, test } from "bun:test";
import {
  cellCount,
  cellDirections,
  cellsByTechnology,
  cellsView,
  describeCells,
  directionText,
  type StationCell,
  type StationCellList,
} from "./cells";

// A cell shaped like those of GET /v1/stations/{id}/cells, with values from
// Swisscom's file of 12 October 2026.
const file = {
  operator: "swisscom",
  name: "antenna-database_swisscom_2026-10-12.xlsx",
  state: "2026-10-12",
  received: "2026-12-04",
} as const;
const cell: StationCell = {
  file,
  row: 977,
  address: "Carouge GE Rte des Acacias 60 - 62",
  note: "",
  code: "CPIA 1Q",
  stationCode: "CPIA",
  cellCode: "1Q",
  unit: 1,
  standard: 7,
  technology: "5G",
  operator: "swisscom",
  frequencyKHz: 780500,
  band: "700",
  lv95: { east: 2499095, north: 1116104 },
  position: { lat: 46.18, lon: 6.13 },
  azimuth: 25,
  horizontalDiagram: "",
  verticalDiagram: "",
  height: 28.8,
  altitude: 377.4,
  canton: "GE",
  commissioned: "2022-04-21",
  adaptive: false,
  powerLock: false,
  subArrays: null,
  pci: 306,
  startOfOperation: "2020-12-14",
  installationLimitValue: 6,
  dataSheetDate: "2020-03-16",
  dataSheetExemption: null,
  kind: "outdoor",
  distanceToStation: 0,
};

function list(cells: StationCell[], salt = false): StationCellList {
  return {
    attribution: "Source: OFCOM",
    snapshotAttribution: "Source: OFCOM",
    snapshot: {
      publishedAt: "2026-12-06T22:01:56Z",
      sha256: "0".repeat(64),
      sites: 1,
    },
    latestFiles: [
      {
        operator: "swisscom",
        file: { ...file, rows: 1, cells: 1, sha256: "1".repeat(64) },
      },
      { operator: "sunrise", file: null },
      {
        operator: "salt",
        file: salt
          ? {
              ...file,
              operator: "salt",
              name: "salt.xlsx",
              rows: 1,
              cells: 1,
              sha256: "2".repeat(64),
            }
          : null,
      },
    ],
    stationId: "2499095_1116104_Swisscom CPIA",
    cells,
    total: cells.length,
    limit: 1000,
    offset: 0,
  };
}

describe("directionText", () => {
  test("names the nearest of eight directions", () => {
    expect(directionText("en", 0).text).toBe("0° N");
    expect(directionText("en", 22).text).toBe("22° N");
    expect(directionText("en", 23).text).toBe("23° NE");
    expect(directionText("de", 90).text).toBe("90° O");
    expect(directionText("fr", 225).text).toBe("225° SO");
    expect(directionText("en", 359).text).toBe("359° N");
    expect(directionText("en", 360).text).toBe("360° N");
  });

  test("gives an azimuth outside a turn as it is, and none when absent", () => {
    expect(directionText("en", 400)).toEqual({ azimuth: 400, text: "400°" });
    expect(directionText("en", null)).toEqual({
      azimuth: undefined,
      text: "Not stated",
    });
  });
});

describe("describeCells", () => {
  const cells: StationCell[] = [
    { ...cell, technology: "4G", band: "800", frequencyKHz: 806000 },
    { ...cell, row: 15120, azimuth: 270, pci: 12 },
    cell,
    { ...cell, technology: null, band: null, frequencyKHz: 18750 },
  ];

  test("groups by technology, newest first, then band, each by direction", () => {
    const { groups } = describeCells("en", cells);
    expect(groups.map((group) => group.title)).toEqual([
      "5G · 700 MHz",
      "4G · 800 MHz",
      "Technology not stated · in no band",
    ]);
    expect(groups[0]?.cells.map((one) => one.direction)).toEqual([
      "25° NE",
      "270° W",
    ]);
    expect(groups[2]?.cells[0]?.frequency).toBe("18.75 MHz");
    expect(groups[0]?.cells[0]).toMatchObject({
      code: "CPIA 1Q",
      azimuth: 25,
      height: "28.8 m",
      frequency: "780.5 MHz",
      commissioned: "21 April 2022",
      since: "21 Apr 2022",
      technology: "5G",
      band: "Band 700",
      distance: undefined,
    });
    expect(groups[2]?.cells[0]).toMatchObject({
      technology: "Technology not stated",
      band: "in no band",
    });
  });

  test("says once what every cell shares, and names what none gives", () => {
    const { groups, common, blank } = describeCells("en", cells);
    expect(common).toContainEqual({ label: "cells.canton", value: "GE" });
    expect(common).toContainEqual({
      label: "cells.dataSheet",
      value: "16 March 2020",
    });
    expect(blank).toEqual([
      "cells.note",
      "cells.horizontalDiagram",
      "cells.verticalDiagram",
      "cells.subArrays",
    ]);
    // What differs stays with each cell: the PCI and the row.
    const labels = groups[0]?.cells[0]?.others.map((value) => value.label);
    expect(labels).toEqual(["cells.pci", "cells.row"]);
    expect(groups[0]?.cells[0]?.others[1]?.value).toBe(
      "977 of antenna-database_swisscom_2026-10-12.xlsx",
    );
  });

  test("shows a cell's distance to the station only when it is not zero", () => {
    const { groups } = describeCells("en", [
      { ...cell, distanceToStation: 6.25 },
    ]);
    expect(groups[0]?.cells[0]?.distance).toBe("6.3 m");
  });

  test("gives a value the site does not know yet as the API gives it", () => {
    const { groups } = describeCells("en", [
      { ...cell, kind: "rooftop" as StationCell["kind"] },
    ]);
    expect(groups[0]?.cells[0]?.others).toContainEqual({
      label: "sheet.kind",
      value: "rooftop",
    });
  });

  test("keeps each group whole, values the site does not know yet after the others", () => {
    const later = (technology: string, azimuth: number) => ({
      ...cell,
      technology: technology as StationCell["technology"],
      azimuth,
    });
    const { groups } = describeCells("en", [
      later("7G", 10),
      later("6G", 20),
      later("7G", 30),
      { ...cell, technology: null },
      cell,
    ]);
    expect(groups.map((group) => group.title)).toEqual([
      "5G · 700 MHz",
      "6G · 700 MHz",
      "7G · 700 MHz",
      "Technology not stated · 700 MHz",
    ]);
  });

  test("counts a kind not given as not stated", () => {
    const { blank } = describeCells("en", [{ ...cell, kind: "unknown" }]);
    expect(blank).toContain("sheet.kind");
  });

  test("says why no data sheet is required", () => {
    const { groups } = describeCells("fr", [
      { ...cell, dataSheetDate: null, dataSheetExemption: "tunnel" },
    ]);
    expect(groups[0]?.cells[0]?.others).toContainEqual({
      label: "cells.dataSheet",
      value: "Pas exigée, en tunnel",
    });
  });

  test("says a temporary station needs no data sheet", () => {
    const { groups } = describeCells("de", [
      { ...cell, dataSheetDate: null, dataSheetExemption: "temporary" },
    ]);
    expect(groups[0]?.cells[0]?.others).toContainEqual({
      label: "cells.dataSheet",
      value: "Nicht erforderlich, provisorische Anlage",
    });
  });
});

describe("cellDirections", () => {
  const { groups } = describeCells("en", [
    cell,
    { ...cell, row: 2, azimuth: 270 },
    { ...cell, row: 3, technology: "4G", band: "800", frequencyKHz: 806000 },
    { ...cell, row: 4, azimuth: null },
  ]);

  test("lists each azimuth once, with its cells, those without one last", () => {
    expect(cellDirections("en", groups)).toEqual([
      { key: "25", azimuth: 25, label: "25° NE", count: 2 },
      { key: "270", azimuth: 270, label: "270° W", count: 1 },
      { key: "none", azimuth: undefined, label: "None stated", count: 1 },
    ]);
    expect(cellDirections("fr", groups).at(-1)?.label).toBe("Non indiquée");
  });

  test("lists the cells by technology, all of them or one direction's", () => {
    const all = cellsByTechnology(groups, undefined);
    expect(all.map((group) => [group.technology, group.cells.length])).toEqual([
      ["5G", 3],
      ["4G", 1],
    ]);
    const west = cellsByTechnology(groups, "270");
    expect(west).toHaveLength(1);
    expect(west[0]?.cells.map((one) => one.direction)).toEqual(["270° W"]);
    expect(
      cellsByTechnology(groups, "none")[0]?.cells.map((one) => one.direction),
    ).toEqual(["Not stated"]);
    expect(cellsByTechnology(groups, "90")).toEqual([]);
  });
});

describe("cellsView", () => {
  const station = { operator: "swisscom", published: true } as const;

  test("shows the cells with the files in and those missing", () => {
    const view = cellsView("en", station, list([cell]));
    expect(view.type).toBe("cells");
    expect(view).toMatchObject({
      shown: 1,
      total: 1,
      sources: [file],
      files: {
        loaded: "Swisscom (as of 12 October 2026)",
        missing: "Sunrise and Salt",
      },
    });
  });

  test("tells apart each case without cells", () => {
    expect(cellsView("en", station, undefined)).toEqual({ type: "error" });
    expect(cellsView("en", station, list([])).type).toBe("none");
    expect(
      cellsView("en", { ...station, published: false }, list([])).type,
    ).toBe("notPublished");
    expect(
      cellsView("en", { ...station, operator: "sunrise" }, list([])).type,
    ).toBe("noFile");
    expect(
      cellsView("en", { ...station, operator: "sbb" }, list([])).type,
    ).toBe("notRequested");
    expect(
      cellsView("en", { ...station, operator: "salt" }, list([], true)),
    ).toMatchObject({ type: "none", files: { missing: "Sunrise" } });
  });
});

describe("cellCount", () => {
  test("says one cell, or how many", () => {
    expect(cellCount("en", 1)).toBe("1 cell");
    expect(cellCount("de", 14)).toBe("14 Zellen");
  });
});
