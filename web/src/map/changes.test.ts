import { describe, expect, test } from "bun:test";
import {
  type ChangeCollection,
  countGroups,
  defaultChangeFilters,
  inView,
  matchesChange,
  readChangeFilters,
  toChangedSites,
  writeChangeFilters,
} from "./changes";
import { operators } from "./filters";
import type { State } from "./stations";

// Shaped like GET /v1/changes, from 23 November to 23 December 2026.
const state: State = {
  kind: "outdoor",
  powerClass: "medium",
  technologies: ["3G", "4G", "5G"],
  adaptive: false,
  permit: { type: "site_data_sheet", date: "2023-08-15" },
  installationLimitValue: 5,
};
type Feature = ChangeCollection["features"][number];
const feature = (
  id: string,
  coordinates: [number, number],
  properties: Partial<Feature["properties"]>,
): Feature => ({
  type: "Feature",
  id,
  geometry: { type: "Point", coordinates },
  properties: {
    name: id.split("_").slice(2).join("_"),
    operator: "salt",
    change: "changed",
    differences: [],
    ...properties,
  },
});
const snapshot = {
  publishedAt: "2026-11-23T22:01:35Z",
  sha256: "1".repeat(64),
  sites: 22777,
};
const sites = toChangedSites({
  type: "FeatureCollection",
  attribution: "Source: Federal Office of Communications OFCOM",
  from: snapshot,
  to: snapshot,
  features: [
    feature("2637667_1236961_Salt AG_0012C", [7.9365013, 47.2824702], {
      change: "appeared",
      after: state,
    }),
    feature("2637647_1236976_Salt AG_0012C", [7.9362382, 47.2826063], {
      change: "moved",
      differences: ["powerClass"],
      before: state,
      after: { ...state, powerClass: "high" },
      movedFrom: {
        id: "2637654_1236967_Salt AG_0012C",
        coordinates: [7.93633, 47.2825249],
        distance: 11.4,
      },
    }),
    feature("2600640_1199640_Swisscom BMAO", [7.447, 46.948], {
      operator: "swisscom",
      change: "moved",
      before: state,
      after: state,
      movedFrom: {
        id: "2600641_1199640_Swisscom BMAO",
        coordinates: [7.44701, 46.948],
        distance: 1,
      },
    }),
  ],
});
const read = (search: string) => readChangeFilters(new URLSearchParams(search));

describe("toChangedSites", () => {
  test("counts a site that moved with those that changed when another value differs", () => {
    expect(sites.map((site) => site.group)).toEqual([
      "appeared",
      "changed",
      "moved",
    ]);
  });

  test("keeps where a site that moved was", () => {
    expect(sites.map((site) => site.movedFrom)).toEqual([
      undefined,
      { id: "2637654_1236967_Salt AG_0012C", distance: 11.4 },
      { id: "2600641_1199640_Swisscom BMAO", distance: 1 },
    ]);
  });
});

describe("countGroups", () => {
  // The API's counts for that period, for two operators.
  const counts = [
    {
      value: "swisscom" as const,
      appeared: 107,
      disappeared: 90,
      moved: 2668,
      movedAndChanged: 43,
      changed: 202,
    },
    {
      value: "salt" as const,
      appeared: 132,
      disappeared: 44,
      moved: 81,
      movedAndChanged: 81,
      changed: 152,
    },
  ];

  test("groups them as the sites are", () => {
    expect(countGroups(counts, new Set(["salt"]))).toEqual({
      appeared: 132,
      disappeared: 44,
      changed: 233,
      moved: 0,
    });
  });

  test("adds the operators kept", () => {
    expect(countGroups(counts, new Set(operators))).toEqual({
      appeared: 239,
      disappeared: 134,
      changed: 478,
      moved: 2625,
    });
    expect(countGroups(counts, new Set()).appeared).toBe(0);
  });
});

describe("the filters", () => {
  test("hide the sites that only moved until asked for", () => {
    const shown = (search: string) =>
      sites
        .filter((site) => matchesChange(site, read(search)))
        .map((site) => site.group);
    expect(shown("")).toEqual(["appeared", "changed"]);
    expect(shown("change=moved")).toEqual(["moved"]);
    expect(shown("change=moved&operator=salt")).toEqual([]);
    expect(shown("change=")).toEqual([]);
  });

  test("ignore a value they do not know", () => {
    expect(read("change=moved,<b>&operator=salt,none")).toEqual({
      groups: new Set(["moved"]),
      operators: new Set(["salt"]),
    });
  });

  test("come back from the address they write", () => {
    for (const search of [
      "",
      "change=",
      "change=appeared,moved&operator=salt",
      "change=appeared,disappeared,changed,moved",
    ]) {
      const address = new URLSearchParams("from=2026-12-01");
      writeChangeFilters(read(search), address);
      expect(address.get("from")).toBe("2026-12-01");
      expect(readChangeFilters(address)).toEqual(read(search));
    }
  });

  test("write nothing for what the page shows by default", () => {
    const address = new URLSearchParams("change=moved&operator=salt");
    writeChangeFilters(defaultChangeFilters(), address);
    expect(address.toString()).toBe("");
  });
});

describe("inView", () => {
  test("keeps the sites in the part of the map shown", () => {
    const bern = { west: 7.4, south: 46.9, east: 7.5, north: 47 };
    expect(inView(sites, bern).map((site) => site.name)).toEqual([
      "Swisscom BMAO",
    ]);
  });

  test("keeps every site without a map", () => {
    expect(inView(sites, undefined)).toEqual(sites);
  });
});
