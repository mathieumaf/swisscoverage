# Roadmap

The order of work, from today to a public site. Each step is one pull request,
or a short series, that can ship on its own. [architecture.md](architecture.md)
describes the target and [decisions.md](decisions.md) the reasons.

A step is done when its "done when" lines are true on `main`. The pull request
that completes a step updates this page.

Every step also keeps the other pages true. Whatever it makes wrong, it fixes
in the same pull request, and in particular:

- `AGENTS.md`: the Proof section whenever a step adds something that runs (how
  to run it against throwaway data, and which commands are off limits), and the
  risk paths whenever files move.
- `docs/security/threat-model.md`: whenever a step adds a database, an API, a
  server or a deployment.
- `docs/architecture.md`: the state of each part, from planned to exists.

## Where we are

| Done                                                                                                                                                    |
| ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Repository, licence, contribution guide, CI, review rules, security policy                                                                              |
| Step 1: the `swisscoverage` program in Go, with its `parse` command and the parser for OFCOM's file, tested on real samples                             |
| Step 2: the database, its schema, and the `migrate` and `ingest` commands, which load the archive and record what changed from one snapshot to the next |
| Step 3: the public API, read-only, served by the `serve` command, and its contract in `openapi.json`                                                    |
| Step 4: the website, with the map of every station, its filters and search, a page per station with its history, in four languages                      |
| Step 5: the API's documentation, a page of the website in four languages generated from `openapi.json`, with examples that run as they are              |
| Step 6: online at `swisscoverage.ch` and `api.swisscoverage.ch`, through Cloudflare, from a cluster at Infomaniak, deployed by GitHub after approval    |
| Daily archive of OFCOM's file, running since 23 November 2026 (`swisscoverage-data`), with an index of its snapshots                                    |
| Architecture and decisions written down                                                                                                                 |

Next: [step 7](#step-7-mcp-server), the MCP server.

Waiting on someone else: a Freedom of Information request for OFCOM's detailed
antenna database was filed on 24 November 2026. Version 1.0 depends on the
answer. See [data-sources.md](data-sources.md).

## Version 0.1: the map is online

The public OFCOM dataset on a map, with filters, behind a public API.

### Step 1. Go foundation (done)

The parser moved to Go, and the repository got its Go toolchain.

- **Added.**
  - `backend/` with the `swisscoverage` program and its first command,
    `parse`: it reads a source file and prints the number of stations, the
    counts per operator, kind and technology, and the warnings. With `-json`
    it prints every station as JSON.
  - The parser in `backend/internal/ofcom`, with the tests of the TypeScript
    parser ported one for one, and tests for what is new now that the parser
    takes the bytes of a file.
  - The sample in `backend/internal/ofcom/testdata/`, Go's directory for test
    data, with a golden file: what the TypeScript parser returned for it.
  - CI: a `backend` job (formatting, `go vet`, `go test`) and a `docs` job
    (Biome). The `check` job gathers them and stays the only required check,
    so branch protection did not change.
- **Proved, once, before the TypeScript parser was removed.** Both parsers
  read the file published on 24 November 2026, with 22,761 sites, and a copy
  of it altered to raise every kind of warning. Their outputs were identical,
  byte for byte, on both.
- **Settled.**
  - Go 1.27.4, the `go` line of `backend/go.mod`, which CI reads.
  - The standard library only, including for the command line.
  - The parser takes the bytes of a file and returns stations and warnings.
    It keeps the names the TypeScript parser gave to its fields.
  - Biome stays at the root, run with Bun, so that Markdown, JSON and YAML
    keep being checked until `web/` brings TypeScript back in step 4. Node is
    no longer needed.
- **Done when.** Both are true:
  - `go test ./...` passes in `backend/`, including the comparison with the
    golden file.
  - `swisscoverage parse` on the day's public file prints about 23,000
    stations and no warning.

### Step 2. Database and import (done)

- **Added.**
  - The schema and its first migration: `snapshot`, `station`,
    `station_state`.
  - The `migrate` and `ingest` commands.
  - Docker Compose with PostGIS, and tests that run against a real database,
    each test in a database of its own.
  - `backend/internal/archive`, which reads the archive's index and files and
    checks them.
  - In the archive repository, the index of snapshots, `snapshots.ndjson`:
    one line per snapshot with its publication time, its checksum, its number
    of sites and the name of its original file. It is rebuilt from the
    repository's history at each run, which also listed the snapshots archived
    before it existed.
- **How the import reads the archive.** It reads the index, downloads each
  original file it has not loaded yet from the archive's releases, verifies its
  checksum, parses it, compares it with the previous snapshot and writes the
  differences.
- **Settled.** `pgx` as the driver and `sqlc` as the generator
  ([decision 7](decisions.md)); migrations as plain SQL files applied by a
  runner of our own ([decision 20](decisions.md)); how history is stored
  ([decision 18](decisions.md)); what the import refuses
  ([decision 19](decisions.md)).
- **Done when.** All are true:
  - Against the Compose database, `ingest` loads every snapshot of the index,
    in order.
  - Running it again changes nothing.
  - Tests cover a site that appears, one that disappears and one that changes,
    and a query returns each of them between two snapshots.

### Step 3. API (done)

- **Added.**
  - The `serve` command, which serves the public API under `/v1`, read-only,
    with these endpoints:
    1. `GET /v1/stations`: every current station in one cacheable GeoJSON
       FeatureCollection, which is what the map loads
       ([decision 12](decisions.md));
    2. `GET /v1/stations/search`: the stations inside a rectangle or around a
       point, filtered by operator, kind, power class and technology;
    3. `GET /v1/stations/{id}`: one station, with its history
       ([decision 22](decisions.md) for the identifier);
    4. `GET /v1/stations/counts`: counts per operator, technology, kind and
       power class;
    5. `GET /v1/snapshots`: the list of snapshots.
  - The `openapi` command, the committed `openapi.json`, and a test, run in
    CI, that fails when the two differ.
  - Validation of every parameter, unknown ones included; ETag and
    `Cache-Control` headers, with 304 for a cache that revalidates
    ([decision 23](decisions.md)); pages of at most 1,000 items for every list
    except the first; gzip; CORS for any origin.
  - Read-only database connections for the API, with a time limit on each
    statement and on each request.
  - A second migration: spatial indexes on the positions. Without them, a
    search around a point within 50 km took 46 seconds instead of 0.2.
- **Settled.** Huma as the OpenAPI library ([decision 21](decisions.md)); a
  station's identifier ([decision 22](decisions.md)); how responses are
  cached ([decision 23](decisions.md)).
- **Measured.** On the snapshot of 24 November 2026, 22,761 sites: the list of
  every station is 5.6 MB, and 670 KB with gzip.
- **Done when.** Both are true:
  - Each endpoint above answers under `curl` against the Compose database
    loaded from the archive.
  - Each appears in the committed `openapi.json`.

### Step 4. Website and map (done)

- **Adds.** `web/`: the map with filters by operator, technology, kind and
  power class; a search by station label; the pages; the four languages; types
  generated from `openapi.json`; a `web` job in CI.
- **In pull requests, in this order.**
  1. The foundation (done): Astro and TypeScript on Bun, pages rendered on
     a server, the home page in four languages from the API,
     types generated from `openapi.json`, the `web` job in CI.
  2. The map (done), with React and MapLibre GL: every station from
     `GET /v1/stations`, grouped when zoomed
     out, the base map with its attribution, a sheet per station, the
     visitor's position on request, a layout for phones.
  3. Filters and the search by label (done); the address keeps the filters,
     the open station and the map's position, so a view can be shared.
  4. The search by address (done), from the same field: swisstopo's
     location search, entered in [data-sources.md](data-sources.md).
  5. The pages (done): a page per station with its history, which the
     station's sheet links to; a page about the site, its data, its sources
     and what a visitor's browser sends; every text in four languages.
  6. A new look (done): the map's panel, small until a search or a station
     fills it; the filters as chips over the map; a map at the head of each
     station's page; the Manrope font, served by the site; the site's mark
     and its favicon.
- **Decides.**
  - A page per station, or a map only: a page per station, rendered on the
    server ([decision 24](decisions.md)).
  - The base map: OpenFreeMap's Liberty style
    ([decision 25](decisions.md)).
  - Search by address: swisstopo's location search, called from the
    browser ([decision 27](decisions.md)).
- **Done when.** The site runs locally against the local API, shows every
  station of the day, filters them, and is usable on a phone-sized screen.

### Step 5. API documentation (done)

- **Added.** The page `/{lang}/api` of the website, linked from the
  navigation of every page: what the API serves and from where, a first
  request to copy, OFCOM's attribution and its terms, each endpoint with its
  parameters, limits, responses and an example `curl` command, the errors, the
  caching, every type, and links to the contract. Examples for the parameters
  that make them, added to the contract.
- **Decided.**
  - The page is generated from `openapi.json`, as the website is built with
    it: only its frame is translated, and the reference is in the English of
    the contract ([decision 28](decisions.md)).
  - No interactive reference: the contract is linked, for the tools that
    read it.
  - The examples start with the origin of `SWISSCOVERAGE_API_URL`, the one
    the map calls: they run as they are, locally today and online after step 6.
- **Proved.** A reader given only the page, with no access to the
  repository, listed Swisscom's stations within 500 m of a point in Geneva
  with `curl`, then read the nearest one's history.

### Step 6. Going online (done)

- **Adds.** The two images and their build in CI; the Helm chart, checked in
  CI; the cluster; the database with backups; DNS at Cloudflare; the protected
  deployment environment.
- **Decides.** The hostnames; the number of nodes; what Cloudflare caches, and
  whether it connects as a proxy or as a tunnel; the certificates, the
  routing and the backups (decisions 29 to 34); the database and the
  programs as two Helm releases (decision 35).
- **Done when.**
  - The site's public address, chosen in this step, serves the map from the
    cluster.
  - The daily import runs there on its own.
  - A deployment and a rollback have each been done once on purpose.
- **In pull requests.** The step ships as this series, in this order: what
  can be proved on this machine and in CI first, the cluster, which costs
  money, once the chart has run on a throwaway one.
  1. The two images, built and run in CI, and published to `ghcr.io` from
     `main` (done).
  2. The program ready for a cluster: health endpoints for the probes, one
     database role each for the migrations, the import and the API, and an
     address of its own for the website's server to reach the API (done).
  3. The open decisions of step 6 settled in [decisions.md](decisions.md):
     hostnames, nodes, Cloudflare's mode and what it caches, TLS, where the
     backups go (done, decisions 29 to 34). Whether the origin accepts only
     Cloudflare is settled in number 6, once the cluster exists (decision
     36).
  4. The Helm chart's database: CloudNativePG with PostGIS, its backups, its
     roles, and the migrations before each deployment, installed in CI on a
     throwaway cluster (done: two releases, decision 35).
  5. The Helm chart's applications: the API and the website, two replicas
     each, the daily import, the Gateway API routes (decision 34) and the
     network policies, proved on that throwaway cluster, in the release of
     the migrations (done).
  6. The cluster at Infomaniak, its operators, and an access for GitHub
     limited to the application's namespace, and whether the origin accepts
     only Cloudflare (done: decision 36, applied with number 8).
  7. The deployment workflow, through the protected environment, and an alert
     when the daily import fails (done: the Kubernetes API stays reachable,
     decision 37, and the alert watches the public API, decision 38).
  8. DNS and Cloudflare, and a `Cache-Control` of the website's own on its
     pages (decision 32). Also the website's scripts and styles during an
     update: for a few seconds both builds answer, and a page of the new
     one may ask the old one for a file it lacks, a 404 that Cloudflare
     must not keep. And, once the hostnames answer, the certificates of
     Let's Encrypt and the schedule of the alert (done: the site answers
     through Cloudflare, and the origin accepts Cloudflare alone).
  9. The first deployment, a rollback on purpose, and the daily import
     watched for several days (done: deployed and rolled back on 30
     November 2026; the import is watched by the alert of number 7).
- **Proved.** On 30 November 2026, the workflow Deploy, approved by the
  maintainer, deployed `9d31232` over the images of `81969d5`, the API
  first, in 54 seconds; rolled back to `4d193e7`, the website first, in 46
  seconds; and deployed `9d31232` again, in 51 seconds. Through Cloudflare,
  2,504 requests, half to the website and half to the API, during those 25
  minutes, all answered 200. The import had run on its own three times that day: the
  first loaded the snapshot of 29 November, the next two had nothing to
  load.

## Version 0.2: history and assistants

### Step 7. MCP server

- **Adds.** The `mcp` command, with a client generated from `openapi.json`;
  the test that fails when `internal/mcp` imports the API package, the store
  or a database driver; its deployment, without database credentials.
- **Done when.** An assistant connected to the server over Streamable HTTP
  answers "which sites are within one kilometre of these coordinates, and from
  which operators" from live data.

### Step 8. Visible history

- **Adds.** Endpoints for what was added, removed or changed between two dates;
  the deployment map on the website.
- **Done when.** The site shows, for any period since the archive started, the
  sites that appeared, disappeared or changed.

### Step 9. Statistics and downloads

- **Adds.** Charts per operator and technology over time; downloads of the
  current data and of each chart's series, in open formats.
- **Decides.** The source of administrative boundaries, needed for figures per
  canton or municipality. It must be added to
  [data-sources.md](data-sources.md) before any code uses it.
- **Done when.** Each chart's series can be downloaded, every value with the
  snapshot it comes from.

## Version 1.0: the detailed data

Depends on OFCOM's answer to the Freedom of Information request.

- Model and import for antennas and cells: frequency bands, directions, powers
  where granted, heights, commissioning dates.
- Antenna beams on the map, a sheet per antenna, filters by frequency band.
- Vector tiles, since one response can no longer carry everything.
- The fields of the new source documented in
  [data-sources.md](data-sources.md).

## Later

Not planned in detail, and not before 1.0.

- Estimated coverage, computed with the terrain. Likely a separate job in
  Python.
- Speed tests contributed by users, which are the first data the project could
  not rebuild from the archive.
- Community features.
