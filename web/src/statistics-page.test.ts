import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import { dev } from "astro";
import type { CellCounts } from "./statistics/cells";
import type { CantonCounts, MunicipalityCounts } from "./statistics/places";
import type { CountHistory } from "./statistics/series";

// The page of statistics, rendered by Astro's dev server against an API that
// this test serves on this machine with answers written here.

const technologies = (g4: number, g5: number) => [
  { value: "2G" as const, stations: 0 },
  { value: "3G" as const, stations: 0 },
  { value: "4G" as const, stations: g4 },
  { value: "5G" as const, stations: g5 },
];
const day = (
  publishedAt: string,
  swisscom: [number, number],
  salt: [number, number],
): CountHistory["snapshots"][number] => ({
  snapshot: {
    publishedAt,
    sha256: "1".repeat(64),
    sites: swisscom[0] + salt[0],
  },
  stations: swisscom[0] + salt[0],
  technologies: technologies(swisscom[0] + salt[0], swisscom[1] + salt[1]),
  operators: [
    {
      value: "swisscom",
      stations: swisscom[0],
      technologies: technologies(...swisscom),
    },
    { value: "salt", stations: salt[0], technologies: technologies(...salt) },
  ],
});
const history: CountHistory = {
  attribution: "Source: Federal Office of Communications OFCOM",
  snapshots: [
    day("2026-11-23T22:01:35Z", [10_051, 7_237], [6_648, 6_184]),
    day("2026-12-23T23:30:00Z", [10_068, 7_279], [6_640, 6_285]),
  ],
};

const cellFile = (operator: "swisscom" | "salt", cells: number) => ({
  operator,
  name: `antenna-database_${operator}_2026-10-12.xlsx`,
  state: "2026-10-12",
  received: "2026-12-04",
  rows: cells,
  cells,
  sha256: "2".repeat(64),
});
const cells = (g4: number, g5: number) => [
  { value: "2G" as const, cells: 0 },
  { value: "3G" as const, cells: 0 },
  { value: "4G" as const, cells: g4 },
  { value: "5G" as const, cells: g5 },
];
// Sunrise's file is missing, and two of Salt's cells state no technology.
const cellCounts: CellCounts = {
  attribution: "Source: Federal Office of Communications OFCOM",
  operators: [
    {
      operator: "swisscom",
      file: cellFile("swisscom", 116_412),
      technologies: cells(73_804, 42_608),
    },
    { operator: "sunrise", file: null, technologies: [] },
    {
      operator: "salt",
      file: cellFile("salt", 58_206),
      technologies: cells(38_000, 20_204),
    },
  ],
};

// Bern has more sites than Zurich, and fewer with 5G.
const place = (stations: number, g5: number) => ({
  stations,
  technologies: technologies(stations, g5),
  operators: [
    { value: "salt" as const, stations: 2, technologies: technologies(2, 1) },
  ],
});
const source = {
  attribution: "Source: Federal Office of Communications OFCOM",
  snapshot: {
    publishedAt: "2026-12-23T23:30:00Z",
    sha256: "1".repeat(64),
    sites: 16_708,
  },
  boundaries: { edition: "2027-01", attribution: "© swisstopo" },
};
const cantonCounts: CantonCounts = {
  ...source,
  cantons: [
    { canton: "ZH", ...place(1_200, 900) },
    { canton: "BE", ...place(1_300, 800) },
  ],
  outside: place(48, 33),
};
const municipalityCounts: MunicipalityCounts = {
  ...source,
  canton: "BE",
  municipalities: [
    { number: 351, name: "Bern", kind: "municipality", ...place(605, 450) },
    { number: 301, name: "Aarberg", kind: "municipality", ...place(9, 7) },
    { number: 9073, name: "Thunersee", kind: "cantonal", ...place(1, 0) },
    { number: 9089, name: "Brienzersee", kind: "cantonal", ...place(0, 0) },
  ],
};

let api: ReturnType<typeof Bun.serve>;
let site: Awaited<ReturnType<typeof dev>>;
let answer: () => Response = () => Response.json(history);
let cellsAnswer: () => Response = () => Response.json(cellCounts);
let cantonsAnswer: () => Response = () => Response.json(cantonCounts);
const environment: Record<string, string> = {
  // The browsers' origin, unlike the server's: nothing answers there.
  SWISSCOVERAGE_API_URL: "http://127.0.0.1:8081",
  ASTRO_TELEMETRY_DISABLED: "1",
  ASTRO_DISABLE_UPDATE_CHECK: "true",
};
const previous: Record<string, string | undefined> = {};

beforeAll(async () => {
  api = Bun.serve({
    hostname: "127.0.0.1",
    port: 0,
    routes: {
      "/v1/stations/counts/history": () => answer(),
      "/v1/cells/counts": () => cellsAnswer(),
      "/v1/stations/counts/cantons": () => cantonsAnswer(),
      "/v1/stations/counts/municipalities": (request) =>
        new URL(request.url).search === "?canton=BE"
          ? Response.json(municipalityCounts)
          : new Response(null, { status: 422 }),
    },
    fetch: () => new Response(null, { status: 404 }),
  });
  environment.SWISSCOVERAGE_SERVER_API_URL = api.url.origin;
  for (const [name, value] of Object.entries(environment)) {
    previous[name] = process.env[name];
    process.env[name] = value;
  }
  // A port chosen once: should the dev server restart, it comes back on it.
  const free = Bun.listen({
    hostname: "127.0.0.1",
    port: 0,
    socket: { data() {} },
  });
  const port = free.port;
  free.stop(true);
  site = await dev({
    root: new URL("..", import.meta.url).pathname,
    logLevel: "silent",
    server: { host: "127.0.0.1", port },
  });
  // The first page compiles the site, which can outlast a test's time limit on
  // a busy machine.
  await page("/en/statistics");
}, 60_000);

afterAll(async () => {
  await site?.stop();
  api?.stop(true);
  for (const [name, value] of Object.entries(previous)) {
    if (value === undefined) {
      delete process.env[name];
    } else {
      process.env[name] = value;
    }
  }
});

async function page(path: string): Promise<{ status: number; html: string }> {
  const response = await fetch(`http://127.0.0.1:${site.address.port}${path}`, {
    redirect: "manual",
  });
  return {
    status: response.status,
    html: (await response.text())
      .replace(/&#(x27|39);/g, "'")
      .replace(/&(amp|#38);/g, "&"),
  };
}

const text = (html: string) =>
  html
    .replace(/<[^>]+>/g, " ")
    .replace(/\s+/g, " ")
    .trim();
// A chart's section, without the copy Astro sends in a template.
const chart = (html: string, id: string) =>
  text(
    html
      .replace(/<template[\s\S]*?<\/template>/g, "")
      .match(new RegExp(`<section id="${id}"[\\s\\S]*?</section>`))?.[0] ?? "",
  );

describe("the page of statistics", () => {
  test("shows both charts and their numbers, without JavaScript", async () => {
    const { status, html } = await page("/en/statistics");
    expect(status).toBe(200);
    // The days are those in Switzerland: 23:30 UTC is the next one.
    expect(text(html.match(/<p id="summary"[\s\S]*?<\/p>/)?.[0] ?? "")).toBe(
      "16'708 sites in the data published on 24 December 2026: +9 since 23 November 2026, the first day of the archive.",
    );
    const operators = chart(html, "operators");
    expect(operators).toContain("Swisscom 10'068 +17");
    expect(operators).toContain("Salt 6'640 -8");
    expect(operators).toContain("SBB 0 0");
    expect(chart(html, "technologies")).toContain("5G 13'564 +143");
    // A line per operator, then per technology, outside Astro's hidden copies.
    const shown = html.replaceAll(/<template[\s\S]*?<\/template>/g, "");
    expect(shown.match(/<path[^>]*vector-effect/g)).toHaveLength(5 + 4);
  });

  test("shows the cells of each operator's file, and whose is missing", async () => {
    const { html } = await page("/en/statistics");
    const section = chart(html, "cells");
    expect(section).toContain(
      "174'618 cells in the antenna files of Swisscom and Salt.",
    );
    expect(section).toContain(
      "Swisscom 116'412 cells 4G 73'804 5G 42'608 From Swisscom's file as of 12 October 2026",
    );
    expect(section).toContain(
      "Sunrise No antenna file yet: its number of cells is unknown.",
    );
    expect(section).toContain("5G 20'204 Technology not stated 2 From Salt's");
    expect(section).toContain("antenna database, obtained under the Freedom");
    // The bars are drawn to one scale.
    const bars = html.match(/<section id="cells"[\s\S]*?<\/section>/)?.[0];
    expect(bars?.match(/(?<=style="width: )\d+%/g)).toEqual(["100%", "50%"]);
    expect(html).toContain('href="http://127.0.0.1:8081/v1/cells/counts.csv"');
  });

  test("shows the charts without the cells, when only they fail", async () => {
    const log = spyOn(console, "error").mockImplementation(() => {});
    cellsAnswer = () =>
      Response.json({ status: 500, detail: "hunter2" }, { status: 500 });
    try {
      const { status, html } = await page("/en/statistics");
      expect(status).toBe(200);
      expect(chart(html, "cells")).toBe(
        "Cells per operator The cells cannot be loaded right now.",
      );
      expect(chart(html, "operators")).toContain("Swisscom 10'068 +17");
      expect(html).not.toContain("hunter2");
    } finally {
      cellsAnswer = () => Response.json(cellCounts);
      log.mockRestore();
    }
  });

  test("limits each chart to what its address says, and keeps both", async () => {
    const { html } = await page("/en/statistics?technology=5G&operator=salt");
    expect(chart(html, "operators")).toContain("5G sites per operator");
    expect(chart(html, "operators")).toContain("Swisscom 7'279 +42");
    expect(chart(html, "operators")).toContain("the column stations_5g");
    expect(chart(html, "technologies")).toContain("5G 6'285 +101");
    expect(html).toContain('href="?technology=4G&operator=salt#operators"');
    expect(html).toContain('href="?technology=5G#technologies"');
  });

  test("takes a limit it does not know for none", async () => {
    const { status, html } = await page(
      "/en/statistics?technology=%3Cscript%3E&operator=constructor",
    );
    expect(status).toBe(200);
    expect(chart(html, "operators")).toStartWith("Sites per operator");
    expect(html).not.toContain("operator=constructor");
  });

  test("offers the file from the browsers' origin, never the server's", async () => {
    const { html } = await page("/fr/statistics");
    expect(html).toContain(
      'href="http://127.0.0.1:8081/v1/stations/counts/history.csv"',
    );
    expect(html).not.toContain(api.url.host);
  });

  test("offers every site of the latest snapshot as a file", async () => {
    const { html } = await page("/en/statistics?technology=5G&operator=salt");
    const section = chart(html, "sites");
    // Whatever the charts are limited to: the file holds every site.
    expect(section).toContain("16'708 sites published on 24 December 2026");
    expect(section).toContain("Source: Federal Office of Communications OFCOM");
    expect(html).toContain('href="http://127.0.0.1:8081/v1/stations.csv"');
  });

  test("offers every cell as a file, and says whose are missing", async () => {
    const { html } = await page("/en/statistics?technology=5G&operator=salt");
    const section = chart(html, "all-cells");
    expect(section).toContain("174'618 cells, one per line");
    expect(section).toContain(
      "No antenna file yet from Sunrise: their cells are missing from it.",
    );
    expect(html).toMatch(/to open it\.\s+<strong/);
    expect(section).toContain("antenna database, obtained under the Freedom");
    expect(html).toContain('href="http://127.0.0.1:8081/v1/cells.csv"');
  });

  test("offers no file of cells while no operator has one", async () => {
    cellsAnswer = () =>
      Response.json({
        ...cellCounts,
        operators: cellCounts.operators.map(({ operator }) => ({
          operator,
          file: null,
          technologies: [],
        })),
      });
    try {
      const { html } = await page("/en/statistics");
      expect(chart(html, "cells")).toContain("Sunrise No antenna file yet");
      expect(html).not.toContain("/v1/cells.csv");
    } finally {
      cellsAnswer = () => Response.json(cellCounts);
    }
  });

  test("lists the cantons, the most sites first, and those abroad", async () => {
    const { html } = await page("/en/statistics");
    const section = chart(html, "cantons");
    expect(section).toStartWith("Sites per canton The canton");
    expect(section).toContain("Bern 1'300 Zurich 1'200 Outside Switzerland 48");
    expect(section).toContain(
      "Municipal boundaries: © swisstopo, edition of January 2027",
    );
    for (const name of ["cantons", "municipalities"]) {
      expect(html).toContain(
        `href="http://127.0.0.1:8081/v1/stations/counts/${name}.csv"`,
      );
    }
    // A canton's municipalities show once it is chosen.
    expect(chart(html, "municipalities")).toBe("");
    expect(html).toContain('href="?canton=BE#municipalities"');
  });

  test("limits the cantons to an operator and a technology", async () => {
    const technology = await page("/en/statistics?technology=5G");
    const section = chart(technology.html, "cantons");
    expect(section).toStartWith("Sites per canton (5G)");
    expect(section).toContain("Zurich 900 Bern 800 Outside Switzerland 33");
    const both = await page("/en/statistics?technology=5G&operator=salt");
    expect(chart(both.html, "cantons")).toContain("Bern 1 Zurich 1 Outside");
    expect(both.html).toContain(
      'href="?technology=5G&operator=salt&canton=BE#municipalities"',
    );
  });

  test("lists the municipalities of the canton chosen", async () => {
    const { html } = await page("/en/statistics?canton=BE&technology=5G");
    expect(chart(html, "municipalities")).toBe(
      "Sites per municipality: Bern (5G) Municipality Sites Aarberg 7 Bern 450 Thunersee – belongs to no municipality 0",
    );
    expect(html).toContain('href="?technology=4G&canton=BE#operators"');
    // One it does not know is none.
    const other = await page("/en/statistics?canton=constructor");
    expect(other.status).toBe(200);
    expect(chart(other.html, "municipalities")).toBe("");
    expect(other.html).not.toContain("canton=constructor");
  });

  test("shows the rest when the counts by place fail", async () => {
    const log = spyOn(console, "error").mockImplementation(() => {});
    try {
      const zurich = await page("/en/statistics?canton=ZH");
      expect(chart(zurich.html, "municipalities")).toContain(
        "The sites per municipality cannot be loaded right now.",
      );
      expect(chart(zurich.html, "cantons")).toContain("Bern 1'300");
      cantonsAnswer = () =>
        Response.json({ status: 500, detail: "hunter2" }, { status: 500 });
      const { status, html } = await page("/en/statistics?canton=BE");
      expect(status).toBe(200);
      expect(chart(html, "cantons")).toBe(
        "Sites per canton The sites per canton cannot be loaded right now.",
      );
      expect(chart(html, "operators")).toContain("Swisscom 10'068 +17");
      expect(html).not.toContain("hunter2");
    } finally {
      cantonsAnswer = () => Response.json(cantonCounts);
      log.mockRestore();
    }
  });

  test("shows the numbers of an archive of one snapshot", async () => {
    answer = () =>
      Response.json({ ...history, snapshots: history.snapshots.slice(0, 1) });
    try {
      const { status, html } = await page("/en/statistics");
      expect(status).toBe(200);
      expect(chart(html, "operators")).toContain("Swisscom 10'051 0");
      expect(html).not.toContain("NaN");
    } finally {
      answer = () => Response.json(history);
    }
  });

  test("still renders when the API fails, without its details", async () => {
    const log = spyOn(console, "error").mockImplementation(() => {});
    answer = () =>
      Response.json(
        { status: 500, detail: "postgres://reader:hunter2@db.internal" },
        { status: 500 },
      );
    try {
      const { status, html } = await page("/de/statistics");
      expect(status).toBe(200);
      expect(html).toContain("Die Daten können zurzeit nicht geladen werden.");
      expect(html).not.toContain("/v1/stations.csv");
      expect(chart(html, "cells")).toContain("Swisscom 116'412 Zellen");
      expect(html).not.toContain("hunter2");
    } finally {
      answer = () => Response.json(history);
      log.mockRestore();
    }
  });
});
