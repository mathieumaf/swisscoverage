import { describe, expect, test } from "bun:test";
import type { OperatorFile } from "./cells";
import { allFilters, readFilters } from "./filters";
import { legendView } from "./legendView";

// The operators' latest files as GET /v1/cells/files gave them on
// 7 December 2026: Swisscom's and Sunrise's, and none from Salt.
const latest: OperatorFile[] = [
  {
    operator: "swisscom",
    file: {
      operator: "swisscom",
      name: "antenna-database_swisscom_2026-10-12.xlsx",
      state: "2026-10-12",
      received: "2026-12-04",
      rows: 116412,
      cells: 116412,
      sha256:
        "861a540e55306f2855cf9113ed55ce3735deefbb97763f8be5795dab06c99b2c",
    },
  },
  {
    operator: "sunrise",
    file: {
      operator: "sunrise",
      name: "antenna-database_sunrise_2026-09-02.xlsx",
      state: "2026-09-02",
      received: "2026-12-04",
      rows: 60525,
      cells: 60525,
      sha256:
        "31f38d87207a229ecc817e4b96470d78bcec35e8c8d3c54aa9896b6a69fca8ba",
    },
  },
  { operator: "salt", file: null },
];
const ready = { type: "ready" as const, latest };

describe("legendView", () => {
  test("names the operators without a file and the date of each file", () => {
    const view = legendView("en", ready, false, 12, allFilters());
    expect(view.drawn).toBe(true);
    expect(view.summary).toEqual({
      files: "Swisscom 12 Oct 2026 · Sunrise 2 Sept 2026",
      missing: "no Salt",
      error: undefined,
    });
    expect(view.missing).toBe(
      "No antenna file yet from Salt: their cells are missing from the map.",
    );
    expect(view.loaded).toBe(
      "Antenna files in: Swisscom (as of 12 October 2026) and Sunrise (as of 2 September 2026).",
    );
    expect(view.status).toBeUndefined();
  });

  test("says it in each language", () => {
    expect(legendView("fr", ready, false, 12, allFilters()).missing).toBe(
      "Pas encore de fichier d’antennes de Salt : ces cellules manquent sur la carte.",
    );
    expect(legendView("fr", ready, false, 8, allFilters()).summary).toEqual({
      files: "Swisscom 12 oct. 2026 · Sunrise 2 sept. 2026",
      missing: "sans Salt",
      error: undefined,
    });
    expect(
      legendView("de", ready, false, 8, allFilters()).summary.missing,
    ).toBe("ohne Salt");
    expect(
      legendView("it", ready, false, 8, allFilters()).summary.missing,
    ).toBe("senza Salt");
    // Below zoom 9, it says to zoom in to see the cells.
    expect(legendView("fr", ready, false, 8, allFilters()).hint).toBe(
      "Zoomez pour voir les cellules des fichiers d’antennes.",
    );
    expect(legendView("de", ready, false, 8, allFilters()).hint).toBe(
      "Vergrössern Sie die Karte, um die Zellen der Antennendateien zu sehen.",
    );
    expect(legendView("it", ready, false, 8, allFilters()).hint).toBe(
      "Ingrandisci la mappa per vedere le celle dei file delle antenne.",
    );
  });

  test("says nothing is missing once every operator has a file", () => {
    const view = legendView(
      "en",
      {
        type: "ready",
        latest: latest.map((entry) =>
          entry.file === null
            ? {
                operator: "salt",
                file: {
                  operator: "salt",
                  name: "antenna-database_salt_2027-01-15.xlsx",
                  state: "2027-01-15",
                  received: "2027-02-01",
                  rows: 1,
                  cells: 1,
                  sha256: "0".repeat(64),
                },
              }
            : entry,
        ),
      },
      false,
      12,
      allFilters(),
    );
    expect(view.missing).toBeUndefined();
    expect(view.summary.missing).toBeUndefined();
    expect(view.summary.files).toContain("Salt 15 Jan 2027");
    expect(view.loaded).toContain("Salt (as of 15 January 2027)");
  });

  test("draws no cell while the files load, or when they cannot", () => {
    const loading = legendView(
      "en",
      { type: "loading" },
      false,
      12,
      allFilters(),
    );
    expect(loading.drawn).toBe(false);
    expect(loading.status).toEqual({
      text: "Loading the antenna files…",
      error: false,
    });

    const failed = legendView("en", { type: "error" }, false, 12, allFilters());
    expect(failed.drawn).toBe(false);
    expect(failed.status).toEqual({
      text: "The cells cannot be loaded right now.",
      error: true,
    });
    // Folded, the legend still says so.
    expect(failed.summary).toEqual({
      files: undefined,
      missing: undefined,
      error: "The cells cannot be loaded right now.",
    });
    expect(failed.missing).toBeUndefined();
  });

  test("says when a tile failed, and still names the missing files", () => {
    const view = legendView("en", ready, true, 12, allFilters());
    expect(view.drawn).toBe(true);
    expect(view.status?.error).toBe(true);
    expect(view.summary.error).toBe("The cells cannot be loaded right now.");
    expect(view.summary.missing).toBe("no Salt");
    expect(view.missing).toContain("Salt");
  });

  test("explains the marks of each zoom", () => {
    // While the stations are grouped, up to zoom 8, the map draws no cell.
    for (const zoom of [5.5, 8.99]) {
      const below = legendView("en", ready, false, zoom, allFilters());
      expect(below.scale).toBe("none");
      expect(below.hint).toBe("Zoom in to see the cells of the antenna files.");
      expect(below.drawn).toBe(true);
      // Folded, it still names whose file is missing.
      expect(below.summary.missing).toBe("no Salt");
    }

    const first = legendView("en", ready, false, 9, allFilters());
    expect(first.scale).toBe("positions");

    const places = legendView("en", ready, false, 10, allFilters());
    expect(places.scale).toBe("positions");
    expect(places.hint).toBe("Zoom in to see where the cells point.");

    const directions = legendView("en", ready, false, 12, allFilters());
    expect(directions.scale).toBe("directions");
    expect(directions.hint).toBeUndefined();
  });

  test("warns that a band and a technology are not exact below zoom 12", () => {
    const filters = readFilters(new URLSearchParams("band=3600&technology=5G"));
    expect(legendView("en", ready, false, 10, filters).approximate).toContain(
      "two different cells",
    );
    expect(
      legendView("en", ready, false, 12, filters).approximate,
    ).toBeUndefined();
    expect(
      legendView("en", ready, false, 10, allFilters()).approximate,
    ).toBeUndefined();
    // No cell below zoom 9: nothing to say about them.
    expect(
      legendView("en", ready, false, 8, filters).approximate,
    ).toBeUndefined();
  });
  test("warns that the places do not follow the stations' filters below zoom 12", () => {
    const filters = readFilters(new URLSearchParams("kind=outdoor"));
    expect(legendView("en", ready, false, 10, filters).approximate).toContain(
      "type and power class",
    );
    expect(
      legendView("en", ready, false, 12, filters).approximate,
    ).toBeUndefined();
    const both = readFilters(
      new URLSearchParams("kind=outdoor&band=3600&technology=5G"),
    );
    const text = legendView("en", ready, false, 10, both).approximate;
    expect(text).toContain("two different cells");
    expect(text).toContain("type and power class");
  });
});
