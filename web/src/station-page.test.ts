import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import { dev } from "astro";
import type { StationCell, StationCellList } from "./map/cells";
import type { StationHistory } from "./map/stations";

// The page of a station, rendered by Astro's dev server against an API that
// this test serves on this machine with answers written here. The server
// reaches it at SWISSCOVERAGE_SERVER_API_URL, as it reaches the API inside a
// cluster; the public origin, which browsers call, answers nothing.

const zurich: StationHistory = {
  attribution: "Source: Federal Office of Communications OFCOM",
  id: "2683328_1247916_Sunrise ZH601-1",
  name: "Sunrise ZH601-1",
  code: "ZH601-1",
  operator: "sunrise",
  lv95: { east: 2683328, north: 1247916 },
  position: { lat: 47.3769, lon: 8.5417 },
  published: true,
  firstSeen: "2026-11-23T22:01:35Z",
  total: 2,
  offset: 0,
  limit: 1000,
  periods: [
    {
      from: "2026-11-24T22:01:55Z",
      to: null,
      kind: "outdoor",
      powerClass: "high",
      technologies: ["4G", "5G"],
      adaptive: true,
      permit: { type: "site_data_sheet", date: "2025-05-07" },
      installationLimitValue: 5,
    },
    {
      from: "2026-11-23T22:01:35Z",
      to: "2026-11-24T22:01:55Z",
      kind: "outdoor",
      powerClass: "medium",
      technologies: ["4G", "5G"],
      adaptive: true,
      permit: { type: "site_data_sheet", date: "2025-05-07" },
      installationLimitValue: 5,
    },
  ],
};

// The cells of a station, shaped like GET /v1/stations/{id}/cells, with
// values taken from Sunrise's file of 2 September 2026.
const sunriseFile = {
  operator: "sunrise",
  name: "antenna-database_sunrise_2026-09-02.xlsx",
  state: "2026-09-02",
  received: "2026-12-04",
} as const;
const latestFiles: StationCellList["latestFiles"] = [
  {
    operator: "swisscom",
    file: {
      operator: "swisscom",
      name: "antenna-database_swisscom_2026-10-12.xlsx",
      state: "2026-10-12",
      received: "2026-12-04",
      rows: 116412,
      cells: 116412,
      sha256: "1".repeat(64),
    },
  },
  {
    operator: "sunrise",
    file: { ...sunriseFile, rows: 60525, cells: 60525, sha256: "2".repeat(64) },
  },
  { operator: "salt", file: null },
];
const cell: StationCell = {
  file: sunriseFile,
  row: 5662,
  address: "",
  note: "Micro Outdoor LE 6 Werp",
  code: "ZH601-1 AZ3",
  stationCode: "ZH601-1",
  cellCode: "AZ3",
  unit: null,
  standard: 42,
  technology: "5G",
  operator: "sunrise",
  frequencyKHz: 3750000,
  band: "3600",
  lv95: { east: 2683328, north: 1247916 },
  position: { lat: 47.3769, lon: 8.5417 },
  azimuth: 120,
  horizontalDiagram: "",
  verticalDiagram: "",
  height: 22.6,
  altitude: 424,
  canton: "ZH",
  commissioned: "2019-12-18",
  adaptive: false,
  powerLock: null,
  subArrays: null,
  pci: 959,
  startOfOperation: null,
  installationLimitValue: null,
  dataSheetDate: null,
  dataSheetExemption: "low_power",
  kind: "outdoor_low_power",
  distanceToStation: 0,
};
const cellList = (
  stationId: string,
  cells: StationCell[],
  total = cells.length,
): StationCellList => ({
  attribution:
    "Source: Federal Office of Communications OFCOM, antenna database, obtained under the Freedom of Information Act",
  snapshotAttribution: "Source: Federal Office of Communications OFCOM",
  snapshot: {
    publishedAt: "2026-12-06T22:01:56Z",
    sha256: "3".repeat(64),
    sites: 22815,
  },
  latestFiles,
  stationId,
  cells,
  total,
  limit: 1000,
  offset: 0,
});
const zurichCells = cellList(zurich.id, [
  cell,
  // A 4G cell a few metres from the station, pointing west, with markup in
  // the free text of its file.
  {
    ...cell,
    row: 5700,
    code: "ZH601-1 B<b>Z1</b>",
    cellCode: "B<b>Z1</b>",
    technology: "4G",
    band: "800",
    frequencyKHz: 806000,
    standard: 15,
    azimuth: 270,
    pci: 12,
    note: "<img src=x onerror=alert(1)>",
    distanceToStation: 6,
  },
  { ...cell, row: 5663, code: "ZH601-1 BZ3", azimuth: 240, pci: 960 },
]);

// A station of each case the cells' part of the page tells apart.
const salt: StationHistory = {
  ...zurich,
  id: "2658357_1255984_Salt AG_0001A",
  name: "Salt AG_0001A",
  code: "AG_0001A",
  operator: "salt",
};
const noCells: StationHistory = {
  ...zurich,
  id: "2683312_1247999_Sunrise ZH999-1",
  name: "Sunrise ZH999-1",
  code: "ZH999-1",
};
const crowded: StationHistory = {
  ...zurich,
  id: "2684289_1252923_Sunrise ZE670-1",
  name: "Sunrise ZE670-1",
  code: "ZE670-1",
};
const cellsBroken: StationHistory = {
  ...zurich,
  id: "2600000_1200000_Sunrise CellsBroken",
  name: "Sunrise CellsBroken",
  code: "CellsBroken",
};
const cellsDown: StationHistory = {
  ...cellsBroken,
  id: "2600000_1200000_Sunrise CellsDown",
  name: "Sunrise CellsDown",
};
const ended: StationHistory = {
  ...zurich,
  id: "2600000_1200000_Sunrise Ended",
  name: "Sunrise Ended",
  code: "Ended",
  published: false,
  periods: zurich.periods.map((period) => ({
    ...period,
    to: period.to ?? "2026-12-01T22:01:55Z",
  })),
};

// A label with markup: the page must show it as text.
const markup: StationHistory = {
  ...zurich,
  id: "2600000_1200000_Other <script>alert(1)</script>",
  name: "Other <script>alert(1)</script>",
  code: "<script>alert(1)</script>",
  operator: "other",
};

// Labels as free as OFCOM's text: line breaks, which the pattern of a rest
// parameter refuses, a slash, what looks like an extension, and the most
// characters the API reads in an identifier.
const unusual = [
  "2697745_1261920_Sunrise line\nbreak",
  "2586282_1220213_Salt CR\r\nLF",
  "1_2_Other \u2028\u2029",
  "1_2_Other A/B",
  "1_2_Other x.html",
  `1_2_Swisscom ${"é".repeat(987)}`,
];

// The API's answer for a station's cells.
function cellsAnswer(id: string): Response {
  switch (id) {
    case zurich.id:
      return Response.json(zurichCells);
    case crowded.id:
      // More cells than one page holds: the page shows those it received.
      return Response.json(cellList(id, [cell, cell], 1200));
    case cellsBroken.id:
      return Response.json(
        { status: 503, detail: "postgres://reader:hunter2@db.internal" },
        {
          status: 503,
          headers: { "Content-Type": "application/problem+json" },
        },
      );
    case cellsDown.id:
      // Not JSON: the client fails to read it, as when a proxy answers.
      return new Response("<html>Bad gateway</html>", { status: 502 });
  }
  if (id.endsWith("_Broken") || id.endsWith("_Nothing")) {
    return Response.json(
      { status: 404, detail: "no station has this identifier" },
      {
        status: 404,
        headers: { "Content-Type": "application/problem+json" },
      },
    );
  }
  return Response.json(cellList(id, []));
}

// What the API received, one entry per request: the path and the query.
const received: string[] = [];
let api: ReturnType<typeof Bun.serve>;
let site: Awaited<ReturnType<typeof dev>>;
// The public origin: a port nothing listens on.
const publicOrigin = "http://127.0.0.1:9";
// What the test sets for the site, and what it restores after: the API, and
// no telemetry nor update check, which would call out and write the
// settings that make the dev server restart.
const environment = {
  SWISSCOVERAGE_API_URL: publicOrigin,
  SWISSCOVERAGE_SERVER_API_URL: "",
  ASTRO_TELEMETRY_DISABLED: "1",
  ASTRO_DISABLE_UPDATE_CHECK: "true",
};
const previous: Record<string, string | undefined> = {};

beforeAll(async () => {
  api = Bun.serve({
    hostname: "127.0.0.1",
    port: 0,
    fetch(request) {
      const url = new URL(request.url);
      received.push(url.pathname + url.search);
      // A slash of an identifier is %2F in the path: a path that ends with
      // /cells asks for a station's cells.
      const isCells = url.pathname.endsWith("/cells");
      const id = decodeURIComponent(
        url.pathname.replace("/v1/stations/", "").replace(/\/cells$/, ""),
      );
      if (isCells) {
        return cellsAnswer(id);
      }
      for (const station of [
        zurich,
        markup,
        salt,
        noCells,
        crowded,
        cellsBroken,
        cellsDown,
        ended,
      ]) {
        if (id === station.id) {
          return Response.json(station);
        }
      }
      if (unusual.includes(id)) {
        const name = id.split("_").slice(2).join("_");
        return Response.json({ ...zurich, id, name, code: name });
      }
      if (id.endsWith("_Broken")) {
        return Response.json(
          { status: 500, detail: "postgres://reader:hunter2@db.internal" },
          {
            status: 500,
            headers: { "Content-Type": "application/problem+json" },
          },
        );
      }
      return Response.json(
        { status: 404, detail: "no station has this identifier" },
        {
          status: 404,
          headers: { "Content-Type": "application/problem+json" },
        },
      );
    },
  });
  // The API is read by the site on its first call to it.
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
  return { status: response.status, html: await response.text() };
}

const heading = (html: string) => html.match(/<h1[^>]*>([^<]*)/)?.[1]?.trim();
// What the visitor reads: the content of the page, without its head.
const main = (html: string) => html.match(/<main[^>]*>([\s\S]*)<\/main>/)?.[1];

describe("the page of a station", () => {
  test("shows what OFCOM publishes of it and its history", async () => {
    received.length = 0;
    const { status, html } = await page(
      "/fr/stations/2683328_1247916_Sunrise%20ZH601-1",
    );
    expect(status).toBe(200);
    expect(heading(html)).toBe("Sunrise ZH601-1");
    expect(html).toContain("<title>Sunrise ZH601-1 · swisscoverage</title>");
    expect(html).toContain("Dans les dernières données publiées");
    expect(html).toContain("Historique");
    // The latest period names what changed, the first says it is the first.
    expect(html).toContain("Première publication dans l’archive.");
    expect(html).toMatch(/<del[^>]*>Moyenne, jusqu’à 5000 W<\/del>/);
    expect(html).toContain("Voir sur la carte");
    // Two calls, to the paths of the contract, with the station's id
    // encoded: the station, and its cells.
    expect(received.toSorted()).toEqual([
      "/v1/stations/2683328_1247916_Sunrise%20ZH601-1/cells?limit=1000",
      "/v1/stations/2683328_1247916_Sunrise%20ZH601-1?limit=1000",
    ]);
  });

  test("shows a label with markup as text", async () => {
    const { status, html } = await page(
      `/en/stations/${encodeURIComponent(markup.id)}`,
    );
    expect(status).toBe(200);
    // The description is the one place it is written as it is, inside a
    // quoted attribute, where it is text.
    const description = `<meta name="description" content="${markup.name}, Other:`;
    expect(html).toContain(description);
    expect(html.replace(description, "")).not.toContain(
      "<script>alert(1)</script>",
    );
    expect(heading(html)).toBe("Other &lt;script&gt;alert(1)&lt;/script&gt;");
    expect(html).toContain(
      "<title>Other &lt;script&gt;alert(1)&lt;/script&gt; · swisscoverage</title>",
    );
  });

  test("reaches the page of a station whatever its label holds", async () => {
    for (const id of unusual) {
      received.length = 0;
      const path = `/it/stations/${encodeURIComponent(id)}`;
      for (const address of [path, `${path}/`]) {
        const { status, html } = await page(address);
        expect({ address, status }).toEqual({ address, status: 200 });
        expect(html).toContain(`content="${id.split("_").slice(2).join("_")},`);
      }
      const endpoint = `/v1/stations/${encodeURIComponent(id)}`;
      expect(received.toSorted()).toEqual([
        `${endpoint}/cells?limit=1000`,
        `${endpoint}/cells?limit=1000`,
        `${endpoint}?limit=1000`,
        `${endpoint}?limit=1000`,
      ]);
    }
  });

  test("answers 404 for a station the API does not know", async () => {
    const { status, html } = await page("/fr/stations/1_2_Nothing");
    expect(status).toBe(404);
    expect(html).toContain('<html lang="fr"');
  });

  test("answers 404 without calling the API for an address that is no id", async () => {
    received.length = 0;
    for (const path of [
      "/fr/stations/Sunrise%20ZH601-1",
      "/fr/stations/1_2_",
      "/xx/stations/2683328_1247916_Sunrise%20ZH601-1",
    ]) {
      const { status } = await page(path);
      expect({ path, status }).toEqual({ path, status: 404 });
    }
    expect(received).toEqual([]);
  });

  test("says the station cannot be shown when the API fails, without why", async () => {
    const logged = spyOn(console, "error").mockImplementation(() => {});
    try {
      const { status, html } = await page("/de/stations/1_2_Broken");
      expect(status).toBe(503);
      expect(heading(html)).toBe("Anlage nicht verfügbar");
      expect(html).not.toContain("hunter2");
      expect(main(html)).toBeDefined();
      expect(main(html)).not.toContain("500");
    } finally {
      logged.mockRestore();
    }
  });
});

describe("the cells of a station", () => {
  // The text of the part about cells, without its markup.
  async function cellsOf(path: string): Promise<{
    status: number;
    html: string;
    text: string;
  }> {
    const { status, html } = await page(path);
    const part = html.match(/<section id="cells"[\s\S]*?<\/section>/)?.[0];
    expect(part).toBeDefined();
    const text = (part ?? "")
      .replace(/<[^>]*>/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    return { status, html: part ?? "", text };
  }

  test("are shown by technology and band, with their file and its source", async () => {
    const { status, html, text } = await cellsOf(
      "/en/stations/2683328_1247916_Sunrise%20ZH601-1",
    );
    expect(status).toBe(200);
    expect(text).toContain("Cells 3 cells");
    expect(text).toContain(
      "From Sunrise&#39;s file as of 2 September 2026, received from OFCOM on 4 December 2026.",
    );
    expect(text).toContain(
      "Source: Federal Office of Communications OFCOM, antenna database, obtained under the Freedom of Information Act",
    );
    expect(text).toContain("among the sites published on 6 December 2026");
    // The rule for the cells: whose files are in, whose are missing.
    expect(text).toContain(
      "Antenna files in: Swisscom (as of 12 October 2026) and Sunrise (as of 2 September 2026).",
    );
    expect(text).toContain("No file yet: Salt.");
    // The newest technology first, each group by direction.
    const groups = [...html.matchAll(/<h3[^>]*>\s*([^<]+?)\s*</g)].map(
      (match) => match[1],
    );
    expect(groups).toEqual([
      "Same for every cell",
      "5G · 3600 MHz",
      "4G · 800 MHz",
    ]);
    expect(text.indexOf("ZH601-1 AZ3")).toBeLessThan(
      text.indexOf("ZH601-1 BZ3"),
    );
    expect(text).toContain("120° SE");
    expect(text).toContain("22.6 m");
    expect(text).toContain("3750 MHz");
    expect(text).toContain("18 December 2019");
    // What every cell shares is said once, what none gives named once.
    expect(text).toContain("Canton ZH");
    expect(text).toContain("Not stated for any cell: Address, Unit number");
    // The distance to the station, only where it is not zero.
    expect(text.match(/From the station&#39;s position/g)).toHaveLength(1);
    expect(text).toContain("From the station&#39;s position 6 m");
    // An arrow turned to where each cell points.
    expect(html).toContain('transform="rotate(120)"');
    expect(html).toContain('transform="rotate(270)"');
    // Text from the file is text, never markup.
    expect(html).not.toContain("<b>Z1</b>");
    expect(html).not.toContain("<img");
    expect(html).toContain("ZH601-1 B&lt;b&gt;Z1&lt;/b&gt;");
    expect(html).toContain("&lt;img src=x onerror=alert(1)&gt;");
  });

  test("are said to be missing when the operator has no file", async () => {
    const { status, text } = await cellsOf(
      `/fr/stations/${encodeURIComponent(salt.id)}`,
    );
    expect(status).toBe(200);
    expect(text).toContain(
      "Le site n’a pas encore de fichier d’antennes de Salt",
    );
    expect(text).toContain("Pas encore de fichier : Salt.");
    expect(text).toContain("Swisscom (état au 12 octobre 2026)");
    expect(text).toContain(
      "Source : Office fédéral de la communication OFCOM, banque de données des antennes",
    );
  });

  test("are said to be none when the operator's file has none", async () => {
    const { status, text } = await cellsOf(
      `/de/stations/${encodeURIComponent(noCells.id)}`,
    );
    expect(status).toBe(200);
    expect(text).toContain(
      "Keine Zelle aus der Datei von Sunrise ist dieser Anlage zugeordnet.",
    );
    expect(text).toContain(
      "Aus der Datei von Sunrise, Stand 2. September 2026, vom BAKOM erhalten am 4. Dezember 2026.",
    );
    expect(text).toContain("Noch keine Datei: Salt.");
  });

  test("are said to be linked to published sites only, for a station no longer published", async () => {
    const { status, text } = await cellsOf(
      `/en/stations/${encodeURIComponent(ended.id)}`,
    );
    expect(status).toBe(200);
    expect(text).toContain(
      "Cells are linked only to the sites of the latest published data",
    );
  });

  test("say how many are not shown beyond one page", async () => {
    const { status, text } = await cellsOf(
      `/it/stations/${encodeURIComponent(crowded.id)}`,
    );
    expect(status).toBe(200);
    expect(text).toMatch(/Sono mostrate le prime 2 celle su 1\D?200\./);
  });

  test("cannot be loaded when the API fails, and the page still answers", async () => {
    const logged = spyOn(console, "error").mockImplementation(() => {});
    try {
      for (const station of [cellsBroken, cellsDown]) {
        const { status, html, text } = await cellsOf(
          `/en/stations/${encodeURIComponent(station.id)}`,
        );
        expect({ id: station.id, status }).toEqual({
          id: station.id,
          status: 200,
        });
        expect(text).toContain("The cells cannot be loaded right now.");
        expect(html).not.toContain("hunter2");
        expect(html).not.toContain("503");
        expect(html).not.toContain("Bad gateway");
      }
      // The rest of the page is there.
      const { html } = await page(
        `/en/stations/${encodeURIComponent(cellsBroken.id)}`,
      );
      expect(heading(html)).toBe("Sunrise CellsBroken");
      expect(html).toContain("In the latest published data");
    } finally {
      logged.mockRestore();
    }
  });
});

describe("the addresses of the API", () => {
  test("browsers get the public origin, never the server's", async () => {
    const logged = spyOn(console, "error").mockImplementation(() => {});
    try {
      const { status, html } = await page("/fr/");
      expect(status).toBe(200);
      expect(html).toContain(publicOrigin);
      expect(html).not.toContain(api.url.origin);
    } finally {
      logged.mockRestore();
    }
  });
});

describe("what browsers and caches may keep", () => {
  // status and Cache-Control of a path, as the server answers it.
  async function kept(path: string): Promise<[number, string | null]> {
    const response = await fetch(
      `http://127.0.0.1:${site.address.port}${path}`,
      {
        redirect: "manual",
      },
    );
    await response.arrayBuffer();
    return [response.status, response.headers.get("Cache-Control")];
  }

  test("a page is asked again each time, an error is never kept", async () => {
    const logged = spyOn(console, "error").mockImplementation(() => {});
    try {
      expect(
        await kept("/fr/stations/2683328_1247916_Sunrise%20ZH601-1"),
      ).toEqual([200, "no-cache"]);
      expect(await kept("/fr/about")).toEqual([200, "no-cache"]);
      expect(await kept("/fr/stations/1_2_Nothing")).toEqual([404, "no-store"]);
      expect(await kept("/de/stations/1_2_Broken")).toEqual([503, "no-store"]);
      // A script of another build, as during an update.
      expect(await kept("/_astro/Other.AbCdEf12.js")).toEqual([
        404,
        "no-store",
      ]);
      // The root's redirect says it itself.
      expect(await kept("/")).toEqual([302, "no-cache"]);
    } finally {
      logged.mockRestore();
    }
  });
});

describe("the probe", () => {
  test("answers while the server runs, never cached", async () => {
    const response = await fetch(`http://127.0.0.1:${site.address.port}/livez`);
    expect(response.status).toBe(200);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(await response.text()).toBe("ok\n");
  });
});
