import { afterAll, beforeAll, describe, expect, spyOn, test } from "bun:test";
import { dev } from "astro";
import type { ChangeSummary } from "./map/changes";

// The page of what changed, rendered by Astro's dev server against an API
// that this test serves on this machine with answers written here. The map
// and the list are drawn in the browser, and are not covered.

const snapshots = [
  { publishedAt: "2027-02-10T22:01:15Z", sha256: "3".repeat(64), sites: 22950 },
  { publishedAt: "2026-12-24T22:01:15Z", sha256: "2".repeat(64), sites: 22903 },
  { publishedAt: "2026-11-23T22:01:35Z", sha256: "1".repeat(64), sites: 22777 },
] as const;
const [latest, middle, first] = snapshots;
const none = {
  appeared: 0,
  disappeared: 0,
  moved: 0,
  movedAndChanged: 0,
  changed: 0,
};
const summary: ChangeSummary = {
  attribution: "Source: Federal Office of Communications OFCOM",
  from: middle,
  to: latest,
  stations: none,
  operators: [
    {
      value: "swisscom",
      appeared: 107,
      disappeared: 90,
      moved: 2668,
      movedAndChanged: 43,
      changed: 202,
    },
    { value: "salt", ...none, appeared: 132 },
  ],
};

let api: ReturnType<typeof Bun.serve>;
let site: Awaited<ReturnType<typeof dev>>;
// What the page asked the API for, and whether the API answers.
const received: string[] = [];
let broken = false;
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
    fetch(request) {
      const url = new URL(request.url);
      received.push(url.pathname + url.search);
      if (broken) {
        return Response.json(
          { status: 500, detail: "postgres://reader:hunter2@db.internal" },
          { status: 500 },
        );
      }
      if (url.pathname === "/v1/snapshots") {
        const offset = Number(url.searchParams.get("offset"));
        return Response.json({
          attribution: summary.attribution,
          snapshots: snapshots.slice(offset, offset + 1),
          total: snapshots.length,
          limit: 1,
          offset,
        });
      }
      if (url.pathname === "/v1/changes/counts") {
        return Response.json(
          url.searchParams.get("to") === "2026-11-23"
            ? { ...summary, from: first, to: first }
            : summary,
        );
      }
      return new Response(null, { status: 404 });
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
  // The first page compiles the site, which can outlast a test's time limit on
  // a busy machine.
  await page("/en/changes");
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
  received.length = 0;
  const response = await fetch(`http://127.0.0.1:${site.address.port}${path}`, {
    redirect: "manual",
  });
  return { status: response.status, html: await response.text() };
}

const compared = (html: string) =>
  html.match(/id="compared"[^>]*>([^<]*)/)?.[1]?.trim();
// The totals the server renders, each with its label, in the page's order.
// Astro sends them a second time in a template, which shows nothing.
const totals = (html: string) =>
  [
    ...html
      .replace(/<template[\s\S]*?<\/template>/g, "")
      .replaceAll("&#x27;", "'")
      .replaceAll("’", "'")
      .matchAll(
        /<span[^>]*>([\d']+)<\/span><\/span><span[^>]*>([^<]+)<\/span>/g,
      ),
  ].map(([, count, label]) => `${label} ${count}`);

describe("the page of what changed", () => {
  test("compares the last 30 days, without JavaScript", async () => {
    const { status, html } = await page("/de/changes");
    expect(status).toBe(200);
    expect(received.at(-1)).toBe(
      "/v1/changes/counts?from=2027-01-11&to=2027-02-10",
    );
    // The days of the snapshots compared, which the API names.
    expect(compared(html)).toBe(
      "Die am 24. Dezember 2026 veröffentlichten Daten, verglichen mit den am 10. Februar 2027 veröffentlichten.",
    );
    expect(totals(html)).toEqual([
      "Neu erschienen 239",
      "Verschwunden 90",
      "Geändert 245",
      "Nur verschoben 2'625",
    ]);
    expect(html.match(/data-period aria-current="true">([^<]*)/)?.[1]).toBe(
      "30 Tage",
    );
  });

  test("compares the days of its address, for every operator until scripts run", async () => {
    const { html } = await page(
      "/en/changes?from=2026-12-01&to=2026-12-24&operator=salt",
    );
    expect(received.at(-1)).toBe(
      "/v1/changes/counts?from=2026-12-01&to=2026-12-24",
    );
    expect(totals(html)[0]).toBe("Appeared 239");
    expect(html).toContain('value="2026-12-01"');
    expect(html).toContain('min="2026-11-23"');
  });

  test("asks the API for no day it would refuse", async () => {
    for (const search of [
      "from=1999-01-01&to=2099-01-01",
      "from=%3Cscript%3E",
      "from=2027-02-30&to=x",
    ]) {
      const { status } = await page(`/fr/changes?${search}`);
      expect(status).toBe(200);
      const [, from = "", to = ""] =
        received.at(-1)?.match(/from=([\d-]+)&to=([\d-]+)$/) ?? [];
      expect(from >= "2026-11-23" && from <= to && to <= "2027-02-10").toBe(
        true,
      );
    }
  });

  test("says when both days are the same snapshot", async () => {
    const { html } = await page("/fr/changes?to=2026-11-23");
    expect(compared(html)).toBe(
      "Rien à comparer : les données publiées le 23 novembre 2026 valent pour les deux jours.",
    );
  });

  test("never sends the server's own address of the API to the browser", async () => {
    const { html } = await page("/fr/changes");
    expect(html).toContain("http://127.0.0.1:8081");
    expect(html).not.toContain(api.url.host);
  });

  test("still renders when the API fails, without its details", async () => {
    const log = spyOn(console, "error").mockImplementation(() => {});
    broken = true;
    try {
      const { status, html } = await page("/en/changes");
      expect(status).toBe(200);
      expect(html).toContain("The data cannot be loaded right now.");
      expect(html).not.toContain("hunter2");
      expect(totals(html)).toEqual([]);
    } finally {
      broken = false;
      log.mockRestore();
    }
  });

  test("is not found in a language the site does not have", async () => {
    expect((await page("/es/changes")).status).toBe(404);
  });
});
