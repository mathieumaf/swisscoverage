# Architecture

This page says how swisscoverage is put together and where a change belongs.
The project is at its beginning: each part below is marked **exists** or
**planned**. Update this page in the pull request that makes a planned part
real, or that changes the plan.

Two pages go with it:

- [decisions.md](decisions.md): why each choice was made, what was rejected,
  and what would make us change our mind. This page states the result and
  links there for the reasons.
- [roadmap.md](roadmap.md): the order of work.

## Principles

1. **The archive is the source of truth.** Every daily file from OFCOM is
   kept, in a separate repository,
   [swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data): the
   original, and a line-per-site form that git can compare from one day to the
   next. The database is derived from the archive and can be rebuilt from it at
   any time, so a parsing bug never destroys information.
2. **One API, several clients.** The website, the MCP server and third parties
   all read the same public HTTP API. Neither the website nor the MCP server
   has any other way to the data. A feature that the map needs is a feature of
   the API.
3. **Data only from sources we may use.** Official open data, documents
   obtained under the Freedom of Information Act, and contributions whose
   origin is known. Never data scraped from another website or app. See
   [data-sources.md](data-sources.md).
4. **Reproducible by anyone.** A contributor can run the whole stack locally
   with one command, and anyone can host their own instance. Nothing in the
   repository depends on a service only the maintainer can use.

## How data flows

```mermaid
flowchart LR
  ofcom["OFCOM<br/>public file, replaced every evening"]
  archive["Archive<br/>swisscoverage-data"]
  ingest["Import<br/>swisscoverage ingest"]
  db[("PostgreSQL + PostGIS")]
  api["Public API<br/>swisscoverage serve"]
  web["Website and map<br/>web/"]
  mcp["MCP server<br/>swisscoverage mcp"]
  third["Third-party sites and tools"]
  ai["AI assistants"]

  ofcom -- "copied every day" --> archive
  archive -- "snapshots" --> ingest
  ingest -- "the day's differences" --> db
  db -- "read only" --> api
  api --> web
  api --> mcp
  api --> third
  mcp --> ai
```

Data moves in one direction, from OFCOM to the people who read it. The API
only reads: no visitor can change the data. If the database is lost, the import
loads it again from the archive.

The import reads the original files, which the archive attaches, gzipped, to
one release per year. It finds them and checks them through the archive's
index of snapshots, `snapshots.ndjson`: one line per snapshot with its
publication time, its checksum, its number of sites and the name of its
original file.

The import trusts nothing the archive says. It checks every value of the index
before using it, bounds what it downloads, and loads a file only when its
checksum and its number of sites are the ones the index gives. It loads
snapshots in the order they were published, never rewrites what is loaded,
and stops when the index and the database no longer tell the same story
([decision 19](decisions.md)). Each snapshot is loaded in one transaction, so
a reader sees the day before or the day itself, never a mix.

A typical day:

| When (UTC)          | What happens                                                                                                                      | State                                                |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| around 22:00        | OFCOM replaces its file.                                                                                                          |                                                      |
| 04:17, 10:17, 16:17 | The archive copies it, verifies its checksum and commits it. The later runs find it archived and do nothing.                      | exists                                               |
| 05:30, 11:30, 17:30 | The import loads it: it compares it with the day before and writes the differences. The later runs find it loaded and do nothing. | exists, scheduled by the Helm chart                  |
| afterwards          | The API serves the day's data as soon as the import commits it; the map and the MCP server read it there.                         | the API and the map exist; the MCP server is planned |

## Parts

| Part           | Where                                                                  | State   | Role                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| -------------- | ---------------------------------------------------------------------- | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Archive        | [swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data) | exists  | A separate repository. A scheduled workflow downloads OFCOM's file, checks it against the catalogue, commits it and lists it in the index of snapshots.                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Backend        | `backend/` (Go)                                                        | started | One program, `swisscoverage`. See its commands below.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| Parser         | `backend/internal/ofcom`                                               | exists  | Turns OFCOM's file into a typed model. Pure: no network, no file system, no database, no clock.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Archive reader | `backend/internal/archive`                                             | exists  | Reads the archive's index and files over HTTP, and checks everything it receives.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| Store          | `backend/internal/store`                                               | exists  | The schema, its migrations and the queries, for PostgreSQL with PostGIS. Records each snapshot and what it changed, and reads them back for the API, each request in one read-only transaction. PostGIS converts positions from LV95 to WGS84.                                                                                                                                                                                                                                                                                                                                   |
| API            | `backend/internal/api`, `openapi.json`                                 | exists  | The public, read-only HTTP API and its contract. See [The API](#the-api).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| MCP server     | `backend/internal/mcp`                                                 | planned | Tools for AI assistants. A client of the public API over HTTP, with no access to the database.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| Website        | `web/` (TypeScript)                                                    | started | The map and the pages, in four languages, rendered on a server ([decision 24](decisions.md)). A client of the public API over HTTP. It has the map, on the home page of each language, with filters and a search by label and by address, the latter through swisstopo ([decision 27](decisions.md)); the page's address keeps the filters, the open station and the map's position. Each station has a page with its history, a page tells about the site, its data and its sources, and a page documents the API, generated from `openapi.json` ([decision 28](decisions.md)). |
| Deployment     | `deploy/`, `.github/workflows/`                                        | exists  | Docker Compose for local work and tests; the two images, which CI builds, runs and publishes from `main`; the Helm charts of the database and of the programs, which CI installs in a throwaway cluster; the public cluster at Infomaniak, set up from `deploy/cluster`, behind Cloudflare; the workflow Deploy, after the maintainer's approval; and the alert when the import falls behind. The MCP server's deployment is planned.                                                                                                                                            |

The `swisscoverage` program has four commands that run in production and two
that are tools for developers. All exist today except `mcp`. `serve`,
`ingest` and `migrate` read the address of the database from `DATABASE_URL`;
`serve` opens connections that refuse every write.

| Command   | What it does                                                                 | Runs as               | State   |
| --------- | ---------------------------------------------------------------------------- | --------------------- | ------- |
| `serve`   | Serves the public API.                                                       | a service             | exists  |
| `mcp`     | Serves the MCP tools, by calling the public API.                             | a service             | planned |
| `ingest`  | Loads the snapshots of the archive that the database does not hold yet.      | a daily job           | exists  |
| `migrate` | Applies the schema migrations.                                               | a job before a deploy | exists  |
| `parse`   | Reads a source file and prints what the parser makes of it. Touches nothing. | by hand               | exists  |
| `openapi` | Prints the API contract, to write or to check `openapi.json`.                | by hand and in CI     | exists  |

## Repository layout

Planned, except what is marked as existing.

```
swisscoverage/
├── backend/                   Go; exists
│   ├── Dockerfile             the backend image; exists
│   ├── cmd/swisscoverage/     the program and its commands; exists
│   └── internal/
│       ├── ofcom/             parser for the source file; pure; exists
│       ├── archive/           reads the archive's index and files; exists
│       ├── store/             the database; exists
│       │   ├── migrations/    the schema, one SQL file per change
│       │   ├── queries.sql    every query, written by hand
│       │   ├── query/         the Go code generated from them
│       │   └── storetest/     what the tests of the store and the API share
│       ├── testdb/            a database of its own for each test; exists
│       ├── api/               REST routes and the contract they generate; exists
│       └── mcp/               MCP tools; calls the API over HTTP
├── web/                       TypeScript: website and map; started
│   ├── Dockerfile             the web image; exists
│   ├── server.ts              starts the production server, stops it on SIGTERM
│   └── src/
│       ├── api/               the API client, typed by openapi.json
│       ├── i18n/              the four languages and their messages
│       ├── layouts/           what every page shares
│       ├── styles/            Tailwind and the site's colours, light and dark
│       ├── map/               the map, its panel, filters and the sheet of a
│       │                      station, in React, the map at the head of a
│       │                      station's page, and the words its page shares
│       └── pages/             one file per route, under /{language}/
├── openapi.json               the API contract, generated and committed; exists
├── deploy/
│   ├── compose.yaml           local work and tests, and the images; exists
│   ├── operators.sh           the operators the charts need; exists
│   ├── charts/                the Helm charts: the database, and the programs;
│   │                          exists
│   ├── cluster/               the public cluster's setup, and GitHub's access;
│   │                          exists
│   └── kind/                  a throwaway cluster to install them in; exists
└── docs/                      exists
```

Rules that keep it honest:

- **The parser stays pure.** No network, no file system, no database, no
  environment, no clock. It receives the bytes of a file from the command
  that calls it. Its tests read the samples in `testdata/` and nothing else.
- **`web/` and `internal/mcp` never use server code and never open a database
  connection.** They know the API through its contract only. Two things
  enforce it for the MCP server, which lives in the same program as the API: a
  test fails the build when `internal/mcp` imports `internal/api`,
  `internal/store` or a database driver, and the deployment gives database
  credentials only to the API, the import and the migrations.
- **The archive stays in its own repository**, so cloning the code does not
  download years of data.

## The API contract

`swisscoverage openapi` prints the contract from the code, and the result is
committed as `openapi.json`. A test runs the command and fails when its output
differs from the committed file, so CI fails too. After a change to the API,
`go run ./cmd/swisscoverage openapi > ../openapi.json`, run in `backend/`,
writes the file again, and its diff shows the change to the contract. The
website's types are generated from that file: `bun run generate`, run in
`web/`, writes `web/src/api/schema.ts`, and CI fails when the committed types
are not what the contract produces. The MCP server's client will be generated
from it too.
Huma generates the contract from the routes and their Go types
([decision 21](decisions.md)), and the API serves it at
`/v1/openapi.json`.

The contract is public API: changing it is a High-risk change (see
`AGENTS.md`). The reasons are in [decision 8](decisions.md).

## The API

`swisscoverage serve` answers under `/v1`, read-only. `openapi.json` is the
reference for each parameter and field; this is the outline.

| Endpoint                  | Returns                                                                                                                                              |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /v1/stations`        | Every station of the latest snapshot, as one GeoJSON FeatureCollection, with what the map filters on. Not paginated.                                 |
| `GET /v1/stations/search` | The stations in a rectangle (`bbox`) or within a radius of a point (`lat`, `lon`, `radius`), filtered by operator, kind, power class and technology. |
| `GET /v1/stations/{id}`   | One station, published today or in the past, and its periods, the latest first.                                                                      |
| `GET /v1/stations/counts` | How many stations, in all and for each operator, kind, power class and technology.                                                                   |
| `GET /v1/snapshots`       | The snapshots loaded, the newest first.                                                                                                              |
| `GET /v1/openapi.json`    | The contract.                                                                                                                                        |

- **Positions** are given both as published, in LV95, and in WGS84 as PostGIS
  computes them, to 7 decimals. Searches take WGS84, and distances are in
  metres on the ellipsoid.
- **A station's identifier** is `east_north_label`, its position and its
  label ([decision 22](decisions.md)). It survives a rebuild of the database.
- **Every response that carries data carries OFCOM's attribution**, which its
  terms require, and the snapshot it comes from.
- **Validation.** Every parameter is checked, and an unknown one is refused:
  a typo answers 422 instead of a list that ignores it. So is a parameter
  given twice or left empty, which would otherwise count as given once or not
  at all: a list is written once, with commas. Errors are
  `application/problem+json` (RFC 9457) and say nothing of the server's
  internals.
- **Bounds.** Every list is paginated with `limit`, at most 1,000, and
  `offset`, and says how many items there are in all. The list of every
  station is the exception: the dataset bounds it.
- **Caching** ([decision 23](decisions.md)). A successful response carries an
  ETag computed from its body and `Cache-Control: public, max-age=300`, and a
  request that sends the ETag back gets 304. Errors are not cached. Bodies
  are compressed with gzip for clients that accept it, and any origin may
  read the API from a browser, including with `If-None-Match`, for which it
  answers the preflight.
- **Consistency.** Each request reads in one read-only transaction, so it sees
  one snapshot even while the import commits the next. Before the first
  import, the endpoints that need a snapshot answer 503.
- **Limits on time.** The database stops a statement after 10 seconds, and
  the API a request after 20, with a 503 like any other error. `serve` also
  drops an idle or slow client.
- **Probes.** Outside `/v1` and outside the contract, `serve` answers the
  probes of whatever runs it: `GET /livez` with 200 while it runs, and
  `GET /readyz` with 200 while the database answers too, 503 otherwise,
  without saying why. Neither is cached. The website answers `GET /livez`
  the same way, without calling the API, since its pages answer without it.

## Data model

Three tables are enough for version 0.1, history included. They are created
by the migrations in `backend/internal/store/migrations`, which are the
reference.

| Table           | One row is                                      | Main columns                                                                             |
| --------------- | ----------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `snapshot`      | A file published by OFCOM.                      | `published_at`, `sha256`, `sites`                                                        |
| `station`       | A site: what does not change.                   | `name`, `operator`, `code`, `east`, `north`, `position`, `first_seen`                    |
| `station_state` | What was known of a site between two snapshots. | `valid_from`, `valid_to`, kind, power class, technologies, adaptive, permit, limit value |

- **A snapshot is identified by its publication time.** `first_seen`,
  `valid_from` and `valid_to` are publication times of snapshots
  ([decision 18](decisions.md)).
- **A site is identified by its label and its position together**, because
  OFCOM publishes no stable identifier ([decision 11](decisions.md)).
- **A row of `station_state` covers the whole period during which nothing
  changes.** It starts with the snapshot that first showed its values and ends
  with the first snapshot that no longer did. A site that is stable for a year
  is one row, not 365. A site that is published today has one row without an
  end; a site that left the file has none. "What changed, and when" is then a
  query on `valid_from` and `valid_to`.
- **`east` and `north` are the position as published**, in LV95. `position` is
  the same point in WGS84, computed by PostGIS in the table itself, so no code
  can store a position that disagrees with the published one.
- **A snapshot's row comes from the archive's index**: its publication time
  and its checksum. Its number of sites is counted in the file and must match
  the index.

Two spatial indexes on `station`, one on `position` and one on the same point
as a geography, serve the API's searches in a rectangle and around a point.

A view, `current_station`, joins each site the latest snapshot publishes to
its current state, with its position in WGS84 in degrees. The API's queries
read the sites through it. It leaves the geometry out, so that the rows do
not carry it, and the searches join `station` for it.

A fourth table, `incoming_station`, is the import's workbench: it holds the
stations of the snapshot being loaded while they are compared with what is
known, and is empty the rest of the time.

## Stack

Choices marked "candidate" are confirmed in the roadmap step that introduces
them. Choices marked "open" are questions listed in
[decisions.md](decisions.md).

| Role                 | Choice                                                                                 | Notes                                                                                                                                                              |
| -------------------- | -------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| API, import, MCP     | Go                                                                                     | One static binary. The MCP server may move to another language if Go fits it badly.                                                                                |
| API description      | OpenAPI 3.1, generated from the Go code                                                | Huma, on the standard library's router ([decision 21](decisions.md)).                                                                                              |
| MCP server           | The official MCP SDK for Go                                                            | Read-only tools, served to assistants over Streamable HTTP.                                                                                                        |
| Database             | PostgreSQL with PostGIS                                                                | Spatial queries, history, and the rigorous LV95 to WGS84 transformation.                                                                                           |
| Database access      | SQL written by hand, typed code generated                                              | `pgx` is the driver and `sqlc` the generator.                                                                                                                      |
| Migrations           | Versioned SQL files, forward only                                                      | Applied by `migrate`, with a runner of our own. They stay compatible with the previous version of the program.                                                     |
| Website              | TypeScript; Astro with React for the map                                               | Pages rendered on a server, run by Bun ([decision 24](decisions.md)).                                                                                              |
| Map                  | MapLibre GL                                                                            | OpenFreeMap's Liberty style as the base map ([decision 25](decisions.md)).                                                                                         |
| Checks               | `gofmt`, `go vet`, `go test` against a real database; Biome; `astro check`, `bun test` | One CI job per part, gathered by the job named `check`, the only required one.                                                                                     |
| Local work and tests | Docker Compose                                                                         | PostgreSQL 18 with PostGIS 3.6, and, with the `app` profile, the API and the website from their images.                                                            |
| Production           | Kubernetes, Helm, CloudNativePG, Envoy Gateway, cert-manager                           | Infomaniak's Kubernetes Service in Switzerland, two nodes ([decision 30](decisions.md)); must work on a self-managed cluster.                                      |
| In front of the site | Cloudflare                                                                             | DNS, proxy, cache of the static files and a rate limit on the API ([decision 32](decisions.md)).                                                                   |
| Releases             | GitHub Actions, GitHub container registry, release-please                              | Images without a shell, on distroless bases pinned by digest. A version per release ([decision 39](decisions.md)). Deployment waits for the maintainer's approval. |

The backend has two dependencies: `pgx`, the PostgreSQL driver, and Huma,
which describes and validates the API. Everything else, including the command
line, the HTTP server and router, the HTTP client that reads the archive and
the migration runner, is Go's standard library. The Go version is the `go`
line of `backend/go.mod`, which CI installs.

The TypeScript side runs on Bun, the version in `packageManager` of the root
`package.json`. At the root, Biome checks Markdown, JSON, YAML and the
website's TypeScript. `web/` has its own `package.json`: Astro, its adapter
for a standalone server, `openapi-fetch`, a client typed by the contract,
React, MapLibre GL, which draws the maps, Tailwind CSS, which styles the
pages ([decision 26](decisions.md)), and the Manrope font, in
`@fontsource-variable/manrope`, which the site serves itself so that no
browser asks another server for it. Its development tools are
`@astrojs/check` with TypeScript, which check the `.astro` files too, and
`openapi-typescript`, which generates the types. The server reads two
settings. `SWISSCOVERAGE_API_URL` is the origin of the public API, which
browsers call and the page about the API shows; on this machine it defaults
to `http://127.0.0.1:8080`. `SWISSCOVERAGE_SERVER_API_URL`, when it is set,
is the origin the server itself calls instead, such as the API's address
inside a cluster; browsers never see it.

Queries live in `backend/internal/store/queries.sql`. `go generate ./...`,
run in `backend/`, turns them into the code of `internal/store/query` with
`sqlc`, which reads the schema from the migrations: a query that no longer
matches the tables fails when the code is generated. The generated code is
committed, and CI fails when it is not what the queries produce.

## Deployment

The two images exist, and CI publishes them. The Helm charts of the database
and of the programs exist, and CI installs them in a throwaway cluster. The
public cluster exists, at Infomaniak, set up from `deploy/cluster`, and runs
both releases; the public hostnames point at it, through Cloudflare. The
workflow Deploy deploys to it, once the maintainer approves: it first did
on 30 November 2026, with a rollback on purpose. The choices are
made: the hostnames, the cluster and its nodes,
the database's instances and backups, what Cloudflare does, the
certificates and the routing are decisions 29 to 34, and the two Helm
releases decision 35, in
[decisions.md](decisions.md).

```mermaid
flowchart TB
  users["Visitors, AI assistants, third parties"]
  cf["Cloudflare<br/>DNS, CDN, protection"]
  backup["Object storage<br/>backups"]

  subgraph gh["GitHub"]
    code["Code repository"]
    actions["GitHub Actions<br/>checks, images, deployment"]
    registry["ghcr.io<br/>backend and web images"]
    data["Archive repository<br/>swisscoverage-data"]
  end

  subgraph k8s["Infomaniak Kubernetes Service, Switzerland, two nodes"]
    ingress["Load balancer and Envoy Gateway<br/>TLS by cert-manager"]
    web["web, two replicas<br/>TypeScript"]
    api["api, two replicas<br/>swisscoverage serve"]
    mcp["mcp, two replicas<br/>swisscoverage mcp"]
    job["import, three times a day<br/>swisscoverage ingest"]
    migrate["migrations, before a deploy<br/>swisscoverage migrate"]
    pg[("PostgreSQL + PostGIS<br/>CloudNativePG")]
  end

  users -- "HTTPS" --> cf
  cf -- "what it does not answer itself" --> ingress
  ingress --> web
  ingress --> api
  ingress --> mcp
  web -- "HTTP" --> api
  mcp -- "HTTP" --> api
  api -- "reads" --> pg
  job -- "writes data" --> pg
  migrate -- "changes the schema" --> pg
  job -- "reads snapshots" --> data
  pg --> backup
  code -- "merge to main" --> actions
  actions -- "publishes images" --> registry
  actions -- "helm upgrade, after approval" --> k8s
```

An arrow goes from the one that calls to the one that answers.

- **Two images.** `backend` holds the `swisscoverage` program and runs as the
  API, the MCP server, the import and the migrations, each with its own
  command. `web` holds the website. Both exist: neither has a shell, both run
  as an unprivileged user, and both stop on SIGTERM, which is how Kubernetes
  asks a container to stop. CI builds and publishes them for `linux/amd64`.
- **Replicas.** The website, the API and the MCP server each run twice, so an
  update replaces one while the other answers.
- **Who touches the database.** Each program connects with a role of its
  own, which exists: the migrations as the owner of the schema, the import
  as `swisscoverage_ingest`, which adds snapshots, sites and periods and may
  change only the end of a period, and the API as `swisscoverage_api`, which
  only reads. The migrations create both roles, unable to log in, where the
  owner may create roles, and grant them what they need
  (`0004_roles.sql`). Whoever sets the database up lets them log in, and
  creates them first where the owner may not: in the cluster, CloudNativePG,
  from the database's chart. Every connection goes over TLS, checked against
  the database's own authority, and the database refuses any other. The MCP
  server and the website have no database credentials at all.
- **A release.** A merge to `main` builds both images from the same commit,
  runs them, and, once every check has passed, publishes them to `ghcr.io`
  tagged with that commit: this exists. The workflow Deploy, which the
  maintainer starts for a commit of `main`, waits for the maintainer's
  approval in the protected environment `production`, which holds GitHub's
  access, then deploys that commit's images by their digest, with the
  chart of that commit: the API first, then the website, and the other way
  round for an earlier commit, which is how a rollback is done
  (`deploy/cluster/deploy.sh`, [decision 15](decisions.md)). This exists.
  A version is a release of `main`: the job `release` of CI keeps a pull
  request open with the next version and its changelog, from the titles of
  the commits; merging it tags that commit `vX.Y.Z`, its images with the
  version, and publishes the release on GitHub. The charts carry the
  version ([decision 39](decisions.md)). This exists; the first release,
  0.1.0, is its first pull request.
- **Two versions overlap during an update, and after a rollback.** The schema
  and the API therefore stay compatible with the previous version for as long
  as it may still run or be restored: a migration adds, with a default, and
  does not remove or tighten what the previous version relies on, and a change
  to the API adds without changing what exists. The order matters too: the API
  is updated before the website and the MCP server, and rolled back after
  them, so a client never calls an API older than the one it was built for.
- **Two releases.** The database and the programs are two Helm releases,
  `database` and `swisscoverage`, so that a rollback of the programs leaves
  the database alone, and the migrations run once the database exists and
  before the programs start, as a hook of the second
  ([decision 35](decisions.md)). Both charts exist, in `deploy/charts`.
- **The import** runs three times a day, an hour and a quarter after each
  run of the archive's workflow, which GitHub may start hours late: a
  snapshot is loaded the day it is archived, and a run with nothing new
  changes nothing. The workflow "Import is current" checks from outside,
  45 minutes after each run, that the public API serves what the archive
  held when it started, and fails otherwise, which e-mails the maintainer
  ([decision 38](decisions.md)). It exists.
- **Network policies.** The Gateway's proxies reach the website and the
  API, the website reaches the API, and the API, the import and the
  migrations reach the database, which admits them alone. The import also
  reaches HTTPS, for the archive. Nothing else goes in or out of the
  programs, so the website could not reach the database even if it tried.
- **The cluster.** Infomaniak's Kubernetes Service, in Geneva's Data
  Center 3, Kubernetes 1.37, two nodes of 4 GB, which leave 2.4 GiB each
  to the pods ([decision 30](decisions.md)). Cilium enforces the network
  policies. The backups go to Data Center 4, another building. The load
  balancer accepts Cloudflare's addresses alone, as its list of allowed
  sources, and does not pass on the client's address
  ([decision 36](decisions.md)).
- **Secrets.** The database passwords are created inside the cluster and stay
  there: CloudNativePG creates the owner's, and whoever sets the cluster up
  the import's and the API's, as secrets that the charts name and do not
  create. GitHub holds only an access limited to the application's namespace,
  which upgrades the release `swisscoverage` and keeps Helm's records in
  ConfigMaps. Its Role reads no Secret, and an admission policy lets its
  workloads run the project's images only, read the Secrets the programs
  need and no other, and leave the database's resources alone. Through
  the migrations, it remains the schema's owner. It lives in the protected
  environment `production`, used only once the maintainer approves a run;
  the cluster's Kubernetes API answers any address, protected by these
  credentials ([decision 37](decisions.md)).
- **The database** runs as two instances, a primary and a replica, so that
  draining a node interrupts the API for about half a minute only, while
  the primary moves to the other instance ([decision 31](decisions.md)),
  as a drain tried on purpose measured. A new
  image or new settings move it the same way, after the replica.
- **Backups.** A base backup every day and the write-ahead log continuously,
  to Infomaniak's object storage in Switzerland, kept 14 days. Today they
  only save time, since everything can be rebuilt from the archive. They
  become essential the day the database holds data that cannot be rebuilt,
  such as speed tests. A database restored from them gets what was
  written up to the last write-ahead log archived; the chart restores one
  with a setting (`deploy/charts/README.md`).
- **Cloudflare.** It serves DNS and proxies every public hostname: the
  website, the API and the MCP server. It caches the static files at first,
  follows the `Cache-Control` of the website's pages, which are asked again
  each time, and of its errors, never kept, and limits the requests of each
  address to the API ([decision 32](decisions.md)). Nothing may depend on
  it ([decision 16](decisions.md)).
- **TLS.** cert-manager obtains a certificate from Let's Encrypt for each
  hostname, which Cloudflare checks in Full (strict) mode. Browsers trust it
  too, so the origin can serve them without Cloudflare, once any restriction
  to Cloudflare is lifted ([decision 33](decisions.md)).
- **Routing.** The chart describes the public hostnames with the Gateway API,
  which Envoy Gateway serves; the class of its `Gateway` is a setting
  ([decision 34](decisions.md)). HTTP redirects to HTTPS, `www` to the
  website, and the API's hostname serves `/v1` only, so its probes stay
  inside the cluster.
- **The website renders its pages** ([decision 24](decisions.md)), so the
  `web` image runs a server, Bun with Astro's standalone server, started by
  `web/server.ts`. It holds no credentials and reaches the API at the address
  it is given: inside the cluster, through `SWISSCOVERAGE_SERVER_API_URL`,
  while browsers get the public one.
- **Local and tests.** Docker Compose starts the database
  (`deploy/compose.yaml`). With the `app` profile, the migrations, the API
  and the website join it from their images, each program with its own role,
  and CI runs them the same way. The charts install in a throwaway cluster,
  in Docker (`deploy/kind`), with the operators the public one runs, an
  object store and an archive of its own: CI checks there the roles, TLS,
  the import, the routes, the network policies, the backups, a restore and
  a failover.

The hostnames ([decision 29](decisions.md)): `swisscoverage.ch` for the
website, to which `www.swisscoverage.ch` redirects, `api.swisscoverage.ch`
for the API and `mcp.swisscoverage.ch` for the MCP server.

## Where a change belongs

- **Understanding a source file** (a new label, a new field, a new dataset):
  the parser, `backend/internal/ofcom`, with a test that uses a real sample of
  the file.
- **Anything that needs the database**: `backend/internal/store`. A change to
  the schema is a new file in `migrations/`, never an edit to one that is
  merged, and it keeps the previous version of the program working. A new
  query goes into `queries.sql`.
- **How the archive is read**: `backend/internal/archive`, which checks
  everything it receives.
- **A new question the data should answer**: the API first, with its contract,
  then the website or the MCP server on top of it.
- **How it runs in production**: `deploy/`, and this page.

How the parser treats what it does not expect:

- **A label it does not recognise** never stops the run. The station is kept,
  what the parser does recognise is kept, the rest is set to unknown, null or
  an empty list, and a warning says what was found.
- **A file that is not the dataset** stops the run: not a FeatureCollection,
  or coordinates in another reference system.
- **A feature without a field every station has** (its label, its position, or
  one of the expected properties) also stops the run. That is a change of
  format, not a new label, and it needs a person to look.
- **A position far from Switzerland** is not stored, since it would be
  published there. The parser accepts Switzerland's extent in LV95 widened by
  about 15 km, which keeps the sites OFCOM publishes a few kilometres beyond
  the border. A station outside is left out, with a warning, and the rest of
  the file loads. More than ten such stations stop the run: the file probably
  has its axes swapped or another reference system, and leaving them out would
  end each of them in the history for good.
