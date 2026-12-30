# Architecture

How swisscoverage fits together, and where a change belongs. Why each choice
was made is in [decisions.md](decisions.md); what comes next is in
[roadmap.md](roadmap.md). Update this page when a planned part becomes real.

## In one picture

```mermaid
flowchart LR
  ofcom["OFCOM<br/>daily public file,<br/>antenna database on request"]
  archive["Archive<br/>swisscoverage-data"]
  ingest["swisscoverage ingest"]
  db[("PostgreSQL + PostGIS")]
  api["Public API<br/>swisscoverage serve"]
  web["Website and map<br/>web/"]
  mcp["MCP server<br/>(planned)"]
  others["Third parties"]

  ofcom -- "copied daily" --> archive
  archive -- "snapshots, workbooks" --> ingest
  ingest -- "what changed" --> db
  db -- "read only" --> api
  api --> web
  api --> mcp
  api --> others
```

Data flows one way, from OFCOM to readers. Nobody can write through the API.
If the database is lost, `ingest` rebuilds it from the archive.

## Four principles

1. **The archive is the source of truth.** Every OFCOM file is kept in
   [swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data). The
   database is derived from it ([decision 1](decisions.md)).
2. **One API, every client goes through it.** The website, the MCP server and
   third parties read the same public API. None of them touches the database
   ([decision 2](decisions.md)).
3. **Only data we may use.** Official open data, documents obtained under the
   Freedom of Information Act, and contributions of known origin. Never
   scraped ([data-sources.md](data-sources.md)).
4. **Anyone can run it.** The whole stack runs locally, and nothing depends on
   a service only the maintainer can use.

## Parts

| Part           | Where                                  | State   | Role                                                                                     |
| -------------- | -------------------------------------- | ------- | ---------------------------------------------------------------------------------------- |
| Archive        | `swisscoverage-data` (other repo)      | exists  | Copies OFCOM's file daily, checks it, indexes it. Also holds the antenna database files. |
| Parser         | `backend/internal/ofcom`               | exists  | Turns OFCOM's files into typed data. **Pure**: no network, files, env, DB or clock.      |
| Archive reader | `backend/internal/archive`             | exists  | Reads both of the archive's indexes and their files, and checks all of it.               |
| Boundaries     | `backend/internal/boundaries`          | exists  | The municipalities' outlines, from swisstopo: a file in the program.                     |
| Store          | `backend/internal/store`               | exists  | Schema, migrations and queries.                                                          |
| API            | `backend/internal/api`, `openapi.json` | exists  | The public, read-only HTTP API and its contract.                                         |
| MCP server     | `backend/internal/mcp`                 | planned | Tools for AI assistants. A client of the API, no database access.                        |
| Website        | `web/`                                 | exists  | Map of stations and cells, station pages, changes, statistics, API docs, four languages. |
| Deployment     | `deploy/`, `.github/workflows/`        | exists  | Compose for local work, images, Helm charts, the public cluster.                         |

The backend is one program, `swisscoverage`, with one command per job:

| Command   | Does                                                     | Runs                 |
| --------- | -------------------------------------------------------- | -------------------- |
| `serve`   | Serves the public API (read-only connections)            | service              |
| `mcp`     | Serves the MCP tools by calling the API (planned)        | service              |
| `ingest`  | Loads the snapshots, then the workbooks, not loaded yet  | job, 3 times a day   |
| `migrate` | Applies the schema migrations, then loads the boundaries | job, before a deploy |
| `parse`   | Prints what the parser makes of a file; touches nothing  | by hand              |
| `openapi` | Prints the API contract                                  | by hand and in CI    |

## Repository layout

```
backend/
  cmd/swisscoverage/   the program and its commands
  internal/ofcom/      parsers for OFCOM's files (pure)
  internal/archive/    reads the archive
  internal/boundaries/ the municipalities' outlines, and what makes the file
  internal/store/      migrations/, queries.sql, generated query/
  internal/api/        REST routes, which generate the contract
  internal/testdb/     a database per test
web/
  src/api/             API client, typed from openapi.json
  src/i18n/            the four languages
  src/map/             the maps, their panels and filters (React)
  src/pages/           one file per route, under /{language}/
deploy/
  compose.yaml         local database, and the images
  charts/              Helm charts: database, and the programs
  cluster/             the public cluster's setup
  kind/                a throwaway cluster to test the charts
docs/                  these pages
openapi.json           the API contract, generated and committed
```

## Where a change belongs

| You want to…                               | Change                                                                                  |
| ------------------------------------------ | --------------------------------------------------------------------------------------- |
| Read a new label, field or file from OFCOM | `backend/internal/ofcom`, with a real sample in `testdata/`                             |
| Change the schema                          | A **new** file in `store/migrations/`. Never edit a merged one.                         |
| Add a query                                | `store/queries.sql`, then `go generate ./...`                                           |
| Take a new edition of the boundaries       | [data-sources.md](data-sources.md#municipal-and-cantonal-boundaries-swisstopo) says how |
| Change how the archive is read             | `backend/internal/archive`                                                              |
| Answer a new question with the data        | The API and its contract first, then the website or the MCP server                      |
| Change how it runs in production           | `deploy/`, and this page                                                                |

## Rules that hold everything together

- **The parser stays pure.** It receives bytes and returns stations and
  warnings. Its tests read `testdata/` only.
- **A new label never stops the import.** The station is kept, the unknown
  value becomes unknown, null or empty, and a warning says what was found.
- **A broken file does stop it.** Not the dataset, another coordinate system,
  a missing required field, more than ten positions far from Switzerland, or,
  in a workbook, a text value over 1,000 characters.
- **A position far from Switzerland is left out**, with a warning. "Far"
  means outside Switzerland's LV95 extent widened by about 15 km, which keeps
  the sites OFCOM publishes just across the border.
- **The import only moves forward.** Snapshots load in order, each in one
  transaction, and only after their checksum matches the index. It never
  rewrites what is loaded ([decision 19](decisions.md)). Each operator's
  workbooks are a series of their own: each loads whole, in one transaction,
  once its checksum and rows match the index, and one refused stops only
  itself ([decision 45](decisions.md)).
- **The contract only grows.** `openapi.json` may gain endpoints, parameters
  and fields, never lose or change one. CI fails when it is not what the code
  prints ([decision 8](decisions.md)).
- **Two versions run side by side** during an update and after a rollback. A
  migration adds, with a default; it does not remove or tighten. The API is
  updated before its clients, and rolled back after them.
- **`web/` and `internal/mcp` never touch server code or the database.** They
  know the API through its contract only. Step 7 adds a test that fails the
  build when `internal/mcp` imports `internal/api`, `internal/store` or a
  database driver, and only the API, the import and the migrations get
  database credentials.
- **Few dependencies.** The backend has two: `pgx` and Huma. The command
  line, the HTTP server, router and client, and the migration runner are the
  standard library. Adding one is a decision.
- **One required check.** CI's `check` job gathers every validation job and is
  the only one branch protection requires: a new validation job must feed it.
  `publish` and `release` run after it.

## The API

`swisscoverage serve` answers under `/v1`. `openapi.json` is the reference.

| Endpoint                                 | Returns                                                                                                             |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `GET /v1/stations`                       | Every current station, one GeoJSON collection, for the map. Not paginated.                                          |
| `GET /v1/stations.csv`                   | Every current station with its details, as a table to download. Not paginated.                                      |
| `GET /v1/stations/search`                | Stations in a box or around a point, filtered by operator, kind, power, technology.                                 |
| `GET /v1/stations/{id}`                  | One station and its history.                                                                                        |
| `GET /v1/stations/counts`                | Counts per operator, kind, power class and technology.                                                              |
| `GET /v1/stations/counts/history`        | Each snapshot's counts per operator and technology, oldest first; the same as a table with `.csv`. Not paginated.   |
| `GET /v1/stations/counts/cantons`        | Counts per canton, and outside Switzerland, per operator and technology; the same as a table with `.csv`.           |
| `GET /v1/stations/counts/municipalities` | The same per municipality of a canton; with `.csv`, of every canton.                                                |
| `GET /v1/snapshots`                      | The snapshots loaded, newest first.                                                                                 |
| `GET /v1/changes`                        | The sites that appeared, disappeared, moved or changed between two days, one GeoJSON collection. Not paginated.     |
| `GET /v1/changes/counts`                 | How many did, in all and per operator.                                                                              |
| `GET /v1/stations/{id}/cells`            | A station's cells, each with its file, row and distance to the station.                                             |
| `GET /v1/cells/search`                   | Cells in a box or around a point, by operator, band, technology and kind, each with its station or why it has none. |
| `GET /v1/cells/files`                    | The antenna files loaded, by operator, latest state first.                                                          |
| `GET /v1/cells/counts`                   | How many cells each operator's latest file holds, per technology; the same as a table with `.csv`.                  |
| `GET /v1/cells.csv`                      | Every cell of the latest files with its station, as a table to download. Not paginated.                             |
| `GET /v1/cells/tiles/{z}/{x}/{y}`        | The cells as Mapbox Vector Tiles, zooms 6 to 14: a point per cell from zoom 12, per position below.                 |
| `GET /v1/openapi.json`                   | The contract.                                                                                                       |

- **Station id:** `east_north_label`, such as `2683328_1247916_Sunrise ZE416-1`
  ([decision 22](decisions.md)).
- **Positions:** LV95 as published, and WGS84 computed by PostGIS, to 7
  decimals. Searches take WGS84; distances are metres on the ellipsoid, except
  between a cell and its station: metres on the LV95 grid.
- **Every response with stations** carries OFCOM's attribution and its
  snapshot. Those with cells carry the antenna database's attribution, and, for
  Swisscom, Sunrise and Salt, the latest file their cells come from, or
  `null` ([decision 47](decisions.md#47-cells-in-the-api-per-station-by-area-per-file)).
  Cells are linked to the latest snapshot's sites when read, and the
  responses that link them give that snapshot and its attribution too.
- **Strict parameters:** an unknown, repeated or empty parameter answers 422.
  A list is written once, with commas. Errors are `application/problem+json`
  and reveal nothing internal.
- **Bounded:** lists take `limit` (at most 1,000) and `offset`, and give the
  total, except every current station or every cell at once and the changes
  between two days, which the dataset bounds, and the counts over time, which the number of
  snapshots bounds, usually one a day.
- **CSV:** every current station, every cell of the latest files, the counts
  over time, those per canton and municipality and those of cells are also
  files to download.
  Each line carries its snapshot or antenna file, and the attribution, since a
  saved file loses its headers
  ([decision 54](decisions.md#54-counts-over-time-in-one-response-and-one-table)).
  A text of OFCOM's that a spreadsheet would run as a formula gets an
  apostrophe before it
  ([decision 57](decisions.md#57-every-station-as-a-table-in-one-file)).
  The cells' file is large: it is made once for each state of the data, and
  every request shares it
  ([decision 58](decisions.md#58-every-cell-as-a-table-made-once-and-shared)).
  The website's page of statistics renders the counts on its server and links
  to those files
  ([decisions 55](decisions.md#55-charts-draw-the-change-since-the-first-day)
  and [56](decisions.md#56-cells-per-operator-from-each-ones-latest-file)).
- **Counts per canton and municipality** are kept in the API's memory until
  another snapshot or edition of the boundaries is loaded. They carry
  swisstopo's credit too, and answer 503 before both are loaded
  ([decision 59](decisions.md#59-cantons-and-municipalities-from-the-position)).
- **Days** are days in Switzerland, and stand for the last snapshot published
  that day or before ([decision 52](decisions.md#52-changes-between-two-days-moves-recognised)).
  The website's page of changes renders the period and the totals on its
  server and asks for the changes from the browser
  ([decision 53](decisions.md#53-what-changed-has-a-page-of-its-own)).
- **Cached:** ETag from the body, `max-age=300`, 304 on revalidation, errors
  never cached ([decision 23](decisions.md)). Gzip, and CORS for any origin,
  `If-None-Match` included.
- **Tiles:** binary, so their credit is in the header `Attribution`, the
  snapshot they link to in `Snapshot`, and the files and the operators
  without one in `GET /v1/cells/files`
  ([decision 49](decisions.md#49-cells-tiles-a-point-per-cell-then-per-position)).
  The map draws them under its stations, at an address made of
  `SWISSCOVERAGE_API_URL` and the contract's path, and reads
  `GET /v1/cells/files` to give each file's date and say whose is missing:
  without that answer, it draws no cell. It asks for tiles from zoom 9 only,
  once its stations are no longer grouped
  ([decision 49](decisions.md#49-cells-tiles-a-point-per-cell-then-per-position)).
  From zoom 12 it groups the cells it
  has loaded into a sector per direction of a station
  ([decision 50](decisions.md#50-the-map-draws-a-sector-per-direction)).
- **Consistent:** each request that reads the database does so in one
  read-only transaction, so it sees one state of the data even while the
  import commits the next snapshot.
  Before the first import, endpoints that need a snapshot answer 503, the
  cells of a station and the search of cells included.
- **Time limits:** 10 s per statement, 20 s per request.
- **Probes:** `/livez` and `/readyz`, outside `/v1` and the contract.

## Stack

| Role            | Choice                                                                                      |
| --------------- | ------------------------------------------------------------------------------------------- |
| Backend         | Go (version: `backend/go.mod`); `pgx` and Huma; queries in SQL, Go code generated by `sqlc` |
| Website         | Bun; Astro with its standalone server; React and MapLibre GL; Tailwind CSS; `openapi-fetch` |
| Font            | Manrope, served by the site itself, so no browser asks another server for it                |
| Checks          | `gofmt`, `go vet`, `go test` on a real database; Biome; `astro check`; `bun test`           |
| Local and tests | Docker Compose: PostgreSQL 18 with PostGIS 3.7, and the images with the `app` profile       |

The website's server reads two settings:

- `SWISSCOVERAGE_API_URL`: the API's public origin, which browsers call and
  the API page shows (`http://127.0.0.1:8080` by default).
- `SWISSCOVERAGE_SERVER_API_URL`: when set, the origin the server itself
  calls instead, such as the API's address inside the cluster. Browsers never
  see it.

## Data model

| Table              | One row is                                                     |
| ------------------ | -------------------------------------------------------------- |
| `snapshot`         | A file published by OFCOM, by its publication time             |
| `station`          | A site: label + position, what never changes                   |
| `station_state`    | A period during which a site's published values held           |
| `cell_file`        | An operator's workbook of the antenna database, loaded whole   |
| `cell`             | A cell the parser returned from a workbook: its row and values |
| `territory`        | A municipality, or a lake or forest that belongs to none       |
| `territory_part`   | A piece of a territory's outline, small enough to search       |
| `boundary_edition` | The edition of swisstopo's boundaries those two hold           |

A site stable for a year is one row of `station_state`, not 365. A site
published today has a period without an end ([decision 18](decisions.md)).
The view `current_station` gives today's sites. `incoming_station` is the
import's scratch table. The migrations in `backend/internal/store/migrations`
are the reference.

Cells have no periods, and no stored link to a site
([decisions 44 and 46](decisions.md)). A file is loaded once, in one
transaction, and never changed. The view `current_cell` gives the cells of
each operator's latest file, and the function `cell_site` finds a cell's site
among today's when the API reads, as
[decision 43](decisions.md#43-a-cell-finds-its-site-by-code-then-by-position)
says.

No link between a site and its municipality is stored: the API finds it from
the position ([decision 59](decisions.md#59-cantons-and-municipalities-from-the-position)).

## Production

```mermaid
flowchart TB
  users["Visitors and clients"] --> cf["Cloudflare<br/>DNS, proxy, cache"]
  cf --> gw["Load balancer + Envoy Gateway<br/>TLS by cert-manager"]
  subgraph k8s["Infomaniak Kubernetes, Switzerland, 2 nodes"]
    gw --> web["web ×2"]
    gw --> api["api ×2"]
    web --> api
    api -- "reads" --> pg[("PostgreSQL ×2<br/>CloudNativePG")]
    job["ingest, 3×/day"] -- "writes" --> pg
    mig["migrate, before deploy"] --> pg
  end
  pg --> backup["Object storage<br/>backups, 14 days"]
  gh["GitHub Actions"] -- "deploy after approval" --> k8s
```

| What             | How                                                                                                      |
| ---------------- | -------------------------------------------------------------------------------------------------------- |
| Hostnames        | `swisscoverage.ch`, `api.swisscoverage.ch`, `mcp.swisscoverage.ch` reserved ([29](decisions.md))         |
| Cluster          | Infomaniak, 2 nodes of 4 GB, shared control plane, about CHF 27/month ([30](decisions.md))               |
| Database         | 2 instances, daily base backup + continuous WAL, in Switzerland ([31](decisions.md))                     |
| In front         | Cloudflare as a plain proxy; the origin accepts only Cloudflare ([32](decisions.md), [36](decisions.md)) |
| TLS              | Let's Encrypt at the origin, Cloudflare in Full (strict) ([33](decisions.md))                            |
| Routing          | Gateway API with Envoy Gateway; HTTP redirects to HTTPS ([34](decisions.md))                             |
| Helm             | Two releases: `database` and `swisscoverage`; migrations as a hook ([35](decisions.md))                  |
| Database roles   | One per program: owner for migrations, `swisscoverage_ingest`, `swisscoverage_api` (read only); TLS only |
| Network policies | Only the API, the import and the migrations reach the database                                           |
| Images           | `backend` and `web`, distroless, no shell, non-root, published by CI from `main`                         |
| Deploy           | Workflow Deploy, after the maintainer's approval; images by digest ([15](decisions.md))                  |
| Releases         | release-please; merging its pull request is the release ([39](decisions.md))                             |
| Import alert     | Workflow "Import is current", hourly: the API serves the last import's data ([38](decisions.md))         |

How to run and change each piece: [deploy/cluster/README.md](../deploy/cluster/README.md)
and [deploy/charts/README.md](../deploy/charts/README.md).
