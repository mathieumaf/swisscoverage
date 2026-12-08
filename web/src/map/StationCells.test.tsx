import { describe, expect, test } from "bun:test";
import { renderToStaticMarkup } from "react-dom/server";
import { cellsView, type StationCell, type StationCellList } from "./cells";
import { StationCells } from "./StationCells";

// The sheet's cells, rendered as the server would: what each case says, and
// which cells a chosen direction keeps.

const file = {
  operator: "swisscom",
  name: "antenna-database_swisscom_2026-10-12.xlsx",
  state: "2026-10-12",
  received: "2026-12-04",
} as const;
// A cell of Swisscom's file of 12 October 2026 (station VILR, row 40860).
const cell: StationCell = {
  file,
  row: 40860,
  address: "",
  note: "Macrocell",
  code: "VILR 2Q",
  stationCode: "VILR",
  cellCode: "2Q",
  unit: null,
  standard: 41,
  technology: "5G",
  operator: "swisscom",
  frequencyKHz: 780500,
  band: "700",
  lv95: { east: 2565166, north: 1213564 },
  position: { lat: 47.07217, lon: 6.98001 },
  azimuth: 195,
  horizontalDiagram: "WIEN 033EA06",
  verticalDiagram: "WIEN 008EA25",
  height: 17.9,
  altitude: null,
  canton: "NE",
  commissioned: "2024-10-07",
  adaptive: false,
  powerLock: false,
  subArrays: null,
  pci: 92,
  startOfOperation: null,
  installationLimitValue: null,
  dataSheetDate: null,
  dataSheetExemption: null,
  kind: "outdoor",
  distanceToStation: 0,
};
const cells: StationCell[] = [
  cell,
  { ...cell, row: 40861, code: "VILR 1Q", azimuth: 10, pci: 93 },
  {
    ...cell,
    row: 40862,
    code: "VILR 1P",
    technology: "4G",
    band: "800",
    frequencyKHz: 806000,
    azimuth: 10,
  },
];

function list(found: StationCell[]): StationCellList {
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
      { operator: "salt", file: null },
    ],
    stationId: "2565166_1213564_Swisscom VILR",
    cells: found,
    total: found.length,
    limit: 1000,
    offset: 0,
  };
}

function render(
  operator: "swisscom" | "salt",
  found: StationCellList | undefined,
  direction?: string,
  locale: "en" | "fr" = "en",
): string {
  return renderToStaticMarkup(
    <StationCells
      locale={locale}
      operator={operator}
      view={cellsView(locale, { operator, published: true }, found)}
      pagePath="/en/stations/2565166_1213564_Swisscom%20VILR"
      direction={direction}
      onDirection={() => {}}
    />,
  );
}

// The text of the page, without its tags.
function text(html: string): string {
  return html
    .replace(/<[^>]+>/g, " ")
    .replaceAll("&#x27;", "'")
    .replace(/\s+/g, " ");
}

describe("StationCells", () => {
  test("draws a sector per direction, and lists every cell by technology", () => {
    const html = render("swisscom", list(cells));
    expect(html.match(/<path d="M0 0 /g)).toHaveLength(2);
    const page = text(html);
    expect(page).toContain("3 cells");
    expect(page).toContain("10° N 2");
    expect(page).toContain("195° S 1");
    expect(page).toMatch(/5G 2 .*4G 1/);
    expect(page).toContain("806 MHz Band 800");
    expect(page).toContain("195° S · 17.9 m high · since 7 Oct 2024");
    // The file, whose files are missing, and the credit.
    expect(page).toContain(
      "From Swisscom's file as of 12 October 2026, received from OFCOM on 4 December 2026.",
    );
    expect(page).toContain("No file yet: Sunrise and Salt.");
    expect(page).toContain("antenna database");
    expect(html).toContain(
      'href="/en/stations/2565166_1213564_Swisscom%20VILR#cells"',
    );
  });

  test("keeps only the chosen direction's cells, and marks its button", () => {
    const html = render("swisscom", list(cells), "195");
    const page = text(html);
    expect(page).toContain("780.5 MHz");
    expect(page).not.toContain("806 MHz");
    expect(page).toMatch(/5G 1 /);
    expect(html).toMatch(/aria-pressed="true"[^>]*>195° S/);
    expect(html).toMatch(/aria-pressed="false"[^>]*>All/);
  });

  test("lists every cell when the direction chosen on the map is not here", () => {
    // The tiles and the list are read apart: 120° is in neither.
    const html = render("swisscom", list(cells), "120");
    expect(text(html)).toContain("806 MHz");
    expect(text(html)).toContain("780.5 MHz");
    expect(html).toMatch(/aria-pressed="true"[^>]*>All/);
  });

  test("names the rose's points in the visitor's language", () => {
    const page = text(render("swisscom", list(cells), undefined, "fr"));
    expect(page).toContain(" N E S O ");
  });

  test("draws no rose for cells that state no azimuth", () => {
    const html = render(
      "swisscom",
      list(cells.map((one) => ({ ...one, azimuth: null }))),
    );
    expect(html).not.toContain('<path d="M0 0 ');
    expect(text(html)).not.toContain("Choose a direction");
    expect(text(html)).toContain("806 MHz");
  });

  test("says plainly that Salt has no file yet, without a rose", () => {
    const html = render("salt", list([]));
    expect(html).not.toContain("<svg");
    expect(text(html)).toContain(
      "The site has no antenna file from Salt yet: this station's cells cannot be shown.",
    );
  });

  test("says when the cells cannot be loaded", () => {
    const html = render("swisscom", undefined);
    expect(text(html)).toContain("The cells cannot be loaded right now.");
    expect(html).not.toContain("<svg");
  });

  test("says the cells are loading", () => {
    const html = renderToStaticMarkup(
      <StationCells
        locale="fr"
        operator="swisscom"
        view={undefined}
        pagePath="/fr/stations/x"
        direction={undefined}
        onDirection={() => {}}
      />,
    );
    expect(text(html)).toContain("Chargement des cellules…");
  });
});
