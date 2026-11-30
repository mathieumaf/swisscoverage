import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import { dev } from "astro";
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
      const id = decodeURIComponent(url.pathname.replace("/v1/stations/", ""));
      for (const station of [zurich, markup]) {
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
    // One call, to the path of the contract, with the station's id encoded.
    expect(received).toEqual([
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
      expect(received).toEqual([
        `/v1/stations/${encodeURIComponent(id)}?limit=1000`,
        `/v1/stations/${encodeURIComponent(id)}?limit=1000`,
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
