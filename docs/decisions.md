# Decisions

Why swisscoverage is built the way it is. Each entry gives the choice, the
reason, what was turned down, and what would reopen it.

To change a decision, edit its entry, and the pages that depend on it, in one
pull request. To add one, append it: numbers never change, since the code
cites them.

**Three facts shaped most choices:** the data is small and changes once a day
(23,000 sites, about 200,000 cells later); there is one maintainer, so upkeep
matters more than speed of writing; and anyone should be able to run their own
copy.

## At a glance

| #   | Decision                                                                                                 | Area     |
| --- | -------------------------------------------------------------------------------------------------------- | -------- |
| 1   | [The archive is the source of truth](#1-the-archive-is-the-source-of-truth)                              | Data     |
| 2   | [One public API for every client](#2-one-public-api-for-every-client)                                    | Design   |
| 3   | [Go for the backend](#3-go-for-the-backend)                                                              | Stack    |
| 4   | [TypeScript and Astro for the website](#4-typescript-and-astro-for-the-website)                          | Stack    |
| 5   | [Python later, and apart](#5-python-later-and-apart)                                                     | Stack    |
| 6   | [PostgreSQL with PostGIS](#6-postgresql-with-postgis)                                                    | Stack    |
| 7   | [Hand-written SQL, generated Go code](#7-hand-written-sql-generated-go-code)                             | Backend  |
| 8   | [A generated API contract, committed](#8-a-generated-api-contract-committed)                             | API      |
| 9   | [The MCP server is a client of the API](#9-the-mcp-server-is-a-client-of-the-api)                        | Design   |
| 10  | [One backend program, several commands](#10-one-backend-program-several-commands)                        | Backend  |
| 11  | [A site is its label and its position](#11-a-site-is-its-label-and-its-position)                         | Data     |
| 12  | [One payload of stations, vector tiles later](#12-one-payload-of-stations-vector-tiles-later)            | API      |
| 13  | [The database runs inside the cluster](#13-the-database-runs-inside-the-cluster)                         | Hosting  |
| 14  | [Kubernetes with Helm](#14-kubernetes-with-helm)                                                         | Hosting  |
| 15  | [Deploy from GitHub Actions, after approval](#15-deploy-from-github-actions-after-approval)              | Hosting  |
| 16  | [Cloudflare in front, but nothing depends on it](#16-cloudflare-in-front-but-nothing-depends-on-it)      | Hosting  |
| 17  | [AGPL-3.0 for the code](#17-agpl-30-for-the-code)                                                        | Licence  |
| 18  | [History as periods between snapshots](#18-history-as-periods-between-snapshots)                         | Data     |
| 19  | [The import only moves forward and trusts nothing](#19-the-import-only-moves-forward-and-trusts-nothing) | Data     |
| 20  | [Migrations are plain SQL, forward only](#20-migrations-are-plain-sql-forward-only)                      | Backend  |
| 21  | [Huma describes the API](#21-huma-describes-the-api)                                                     | API      |
| 22  | [Station id is position and label](#22-station-id-is-position-and-label)                                 | API      |
| 23  | [Responses cached by their content](#23-responses-cached-by-their-content)                               | API      |
| 24  | [Server-rendered pages, one per station](#24-server-rendered-pages-one-per-station)                      | Website  |
| 25  | [OpenFreeMap Liberty as the base map](#25-openfreemap-liberty-as-the-base-map)                           | Website  |
| 26  | [Tailwind CSS](#26-tailwind-css)                                                                         | Website  |
| 27  | [swisstopo for address search, from the browser](#27-swisstopo-for-address-search-from-the-browser)      | Website  |
| 28  | [API docs generated from the contract](#28-api-docs-generated-from-the-contract)                         | Website  |
| 29  | [Website and API on separate hostnames](#29-website-and-api-on-separate-hostnames)                       | Hosting  |
| 30  | [Infomaniak Kubernetes, two small nodes](#30-infomaniak-kubernetes-two-small-nodes)                      | Hosting  |
| 31  | [Two database instances, backups in Switzerland](#31-two-database-instances-backups-in-switzerland)      | Hosting  |
| 32  | [Cloudflare as a plain proxy, static files cached](#32-cloudflare-as-a-plain-proxy-static-files-cached)  | Hosting  |
| 33  | [Let's Encrypt at the origin, Full (strict)](#33-lets-encrypt-at-the-origin-full-strict)                 | Hosting  |
| 34  | [Gateway API with Envoy Gateway](#34-gateway-api-with-envoy-gateway)                                     | Hosting  |
| 35  | [Database and programs: two Helm releases](#35-database-and-programs-two-helm-releases)                  | Hosting  |
| 36  | [The origin accepts only Cloudflare](#36-the-origin-accepts-only-cloudflare)                             | Hosting  |
| 37  | [The Kubernetes API stays public](#37-the-kubernetes-api-stays-public)                                   | Hosting  |
| 38  | [The import is watched through the public API](#38-the-import-is-watched-through-the-public-api)         | Hosting  |
| 39  | [Releases by release-please, one version](#39-releases-by-release-please-one-version)                    | Releases |
| 40  | [A cell is its code and frequency, every row kept](#40-a-cell-is-its-code-and-frequency-every-row-kept)  | Data     |
| 41  | [Antenna files archived without personal names](#41-antenna-files-archived-without-personal-names)       | Data     |
| 42  | [Milestones have names; 1.0 is a stable API](#42-milestones-have-names-10-is-a-stable-api)               | Releases |
| 43  | [A cell finds its site by code, then by position](#43-a-cell-finds-its-site-by-code-then-by-position)    | Data     |
| 44  | [Cells are linked to sites when read](#44-cells-are-linked-to-sites-when-read)                           | Data     |
| 45  | [Each operator's files are a series of their own](#45-each-operators-files-are-a-series-of-their-own)    | Data     |
| 46  | [A file's cells are kept whole, without periods](#46-a-files-cells-are-kept-whole-without-periods)       | Data     |
| 47  | [Cells in the API: per station, by area, per file](#47-cells-in-the-api-per-station-by-area-per-file)    | API      |
| 48  | [Vector tiles move to the map's step](#48-vector-tiles-move-to-the-maps-step)                            | API      |
| 49  | [Cells' tiles: a point per cell, then per position](#49-cells-tiles-a-point-per-cell-then-per-position)  | API      |
| 50  | [The map draws a sector per direction](#50-the-map-draws-a-sector-per-direction)                         | Website  |
| 51  | [A theme the visitor picks, and a dark base map](#51-a-theme-the-visitor-picks-and-a-dark-base-map)      | Website  |
| 52  | [Changes between two days, moves recognised](#52-changes-between-two-days-moves-recognised)              | API      |
| 53  | [What changed has a page of its own](#53-what-changed-has-a-page-of-its-own)                             | Website  |
| 54  | [Counts over time, in one response and one table](#54-counts-over-time-in-one-response-and-one-table)    | API      |
| 55  | [Charts draw the change since the first day](#55-charts-draw-the-change-since-the-first-day)             | Website  |
| 56  | [Cells per operator, from each one's latest file](#56-cells-per-operator-from-each-ones-latest-file)     | API      |
| 57  | [Every station as a table, in one file](#57-every-station-as-a-table-in-one-file)                        | API      |
| 58  | [Every cell as a table, made once and shared](#58-every-cell-as-a-table-made-once-and-shared)            | API      |
| 59  | [Cantons and municipalities, from the position](#59-cantons-and-municipalities-from-the-position)        | Data     |

## Entries

Accepted on 24 November 2026 unless a date is given.

### 1. The archive is the source of truth

Every OFCOM file is kept in
[swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data); the
database is derived from it.

- **Why:** OFCOM keeps no history. A day not archived is lost. With the
  archive, a parser bug or a lost database costs time, never data.
- **Instead of:** history only in the database; the archive inside this repo.
- **Revisit when:** the archive outgrows a git repository.

### 2. One public API for every client

The website, the MCP server and third parties read the same API. Nothing else
reaches the data.

- **Why:** if the map needs something the API lacks, everyone lacks it, and it
  shows at once.
- **Instead of:** the website reading the database directly.

### 3. Go for the backend

API, import and MCP server in Go.

- **Why:** a long-lived service run by one person: one static binary, few
  dependencies, a language that does not break old code.
- **Instead of:** TypeScript everywhere (faster-moving ecosystem); Python
  (heavier, nothing needs it yet).
- **Revisit when:** contributor reach matters more than upkeep, or only Python
  has a library we need.

### 4. TypeScript and Astro for the website

Astro for the pages, React and MapLibre GL for the map.

- **Why:** content pages in four languages around one interactive map is what
  Astro is built for.
- **Instead of:** Next.js (heavier), SvelteKit (fewer contributors), TanStack
  Start (younger).
- **Revisit when:** the site becomes one app rather than pages around a map.

### 5. Python later, and apart

No Python until needed. Coverage modelling will be a separate job.

- **Why:** three languages is one too many for one maintainer.
- **Revisit when:** analysis becomes the core of the project before 1.0.

### 6. PostgreSQL with PostGIS

- **Why:** the questions are spatial and temporal, and PostGIS converts the
  Swiss grid to WGS84 exactly (approximations miss by up to 3 m).
- **Instead of:** static files (no real API); SQLite or DuckDB (awkward with
  replicas, no path to user writes).

### 7. Hand-written SQL, generated Go code

Queries in SQL, turned into typed Go by `sqlc`; `pgx` as the driver. No ORM.

- **Why:** PostGIS speaks SQL, and plain queries are easy to review.

### 8. A generated API contract, committed

`swisscoverage openapi` prints the contract; it is committed as
`openapi.json`, and CI fails when the two differ.

- **Why:** every contract change shows in a diff, and the website's types are
  generated from it, so a breaking change fails a build, not production.
- **Instead of:** writing the contract by hand first; GraphQL.
- **Revisit when:** third parties want to review changes before code exists.

### 9. The MCP server is a client of the API

Its own package and deployment, calling the API over HTTP with a generated
client. No database access.

- **Why:** it proves the API is enough, and leaves one path to the data to
  secure.
- **Guardrail:** a test fails if `internal/mcp` imports the API, the store or a
  database driver; its deployment gets no database credentials.
- **Instead of:** MCP tools inside the API.
- **Revisit when:** the Go MCP SDK proves limiting; it can be rewritten alone.

### 10. One backend program, several commands

`serve`, `mcp`, `ingest`, `migrate`, `parse`, `openapi`: one program, one
image. The website is a second image.

- **Why:** one build per commit instead of three to keep in step.
- **Note:** two versions still overlap during an update, so the schema and the
  API stay compatible with the previous one.
- **Revisit when:** the image gets heavy, or one command needs its own
  dependencies.

### 11. A site is its label and its position

- **Why:** OFCOM publishes no stable id, and one label appears at up to 14
  positions.
- **Limit:** a site moved by a few metres looks like a removal plus an
  addition. Between 23 Nov and 6 Dec 2026, about 2,700 Swisscom sites
  moved by one or two metres. Revisited 7 Dec 2026 and kept: cells match by
  code within 100 m
  ([decision 43](#43-a-cell-finds-its-site-by-code-then-by-position)).
- **In the list of changes**, a move is recognised when read
  ([decision 52](#52-changes-between-two-days-moves-recognised)); what is
  stored stays as it is. (Added 22 Dec 2026.)
- **Revisit when:** the archive shows how often sites move.

### 12. One payload of stations, vector tiles later

The map loads every station in one cached GeoJSON response: 5.6 MB, 670 KB
gzipped.

- **Why:** instant filters, and MapLibre clusters the points itself.
- **Revisit when:** it is too heavy on a phone. Cells get tiles of their own
  in step 15 ([decision 48](#48-vector-tiles-move-to-the-maps-step)).
  (Amended 7 Dec 2026.)
- **Cells:** their tiles are
  [decision 49](#49-cells-tiles-a-point-per-cell-then-per-position);
  the stations stay in this payload. (Added 7 Dec 2026.)

### 13. The database runs inside the cluster

PostgreSQL in Kubernetes, run by CloudNativePG.

- **Why:** the same chart works on any cluster; no managed PostGIS was
  available; the data can be rebuilt from the archive.
- **Revisit when:** a managed PostGIS appears, or the database holds data that
  cannot be rebuilt.

### 14. Kubernetes with Helm

Production on Kubernetes, described by Helm charts that also work on a
self-managed cluster. Compose is for local work only.

- **Why:** updates without downtime, and a setup others can reproduce.
- **Cost:** more money and moving parts than one server.
- **Revisit when:** the cost outweighs the benefit.

### 15. Deploy from GitHub Actions, after approval

`main` builds the images. The maintainer starts the workflow Deploy for a
commit; it waits for approval in the `production` environment and deploys
images by digest. An older commit is a rollback. (Amended 30 Nov 2026.)

- **Why:** simple, traceable, nothing reaches production unattended.
- **Instead of:** Argo CD or Flux.
- **Revisit when:** other people deploy, or there are several environments.

### 16. Cloudflare in front, but nothing depends on it

- **Why:** public data that changes daily suits a CDN, and the cluster is not
  exposed directly.
- **Cost:** traffic passes through a company outside Switzerland.
- **Guardrail:** the site and the API work without it; the charts do not
  assume it.

### 17. AGPL-3.0 for the code

The code is licensed under AGPL-3.0-only. The data keeps the terms of its
source.

- **Why:** whoever runs a modified version as a service must share its source.
  Commercial use stays allowed.
- **Instead of:** a permissive licence (closed forks); a non-commercial one
  (not open source).

### 18. History as periods between snapshots

_25 Nov 2026._ A snapshot is identified by its publication time. Each site has
one row per period during which its values held. A site is current when one of
its periods has no end.

- **Why:** a few hundred sites change a day out of 23,000. One row per day
  would be 8 million rows a year saying nothing new.
- **Cells** are kept file by file, without periods
  ([decision 46](#46-a-files-cells-are-kept-whole-without-periods)).

### 19. The import only moves forward and trusts nothing

_25 Nov 2026._ Snapshots load in publication order and must match the
archive's index. The import refuses an older snapshot, a changed checksum, a
file that differs from the index, a date more than a day ahead, and a file
with less than half the previous sites (unless a person allows it).

- **Why:** each snapshot is stored as differences, and the archive is written
  by an unattended job.
- **Consequence:** to take in a late snapshot or a parser fix, reload the
  archive into an empty database.
- **Revisit when:** a rebuild takes too long.

### 20. Migrations are plain SQL, forward only

_25 Nov 2026._ Numbered SQL files embedded in the program, applied by
`migrate`, each in a transaction. A merged file is never edited. About a
hundred lines of our own.

- **Why:** the files are the one description of the schema, and `sqlc` checks
  queries against them. Rollback means running the previous program.
- **Instead of:** golang-migrate, goose, tern.
- **Revisit when:** a migration must run outside a transaction.

### 21. Huma describes the API

_25 Nov 2026._ [Huma](https://huma.rocks) on the standard router generates
the OpenAPI 3.1 contract and validates requests from the Go types.

- **Why:** the contract, the validation and the field docs cannot disagree.
- **Note:** nullable lists, its doc pages and `$schema` are turned off; the API
  serves `openapi.json` itself.
- **Instead of:** ogen, oapi-codegen, swaggo.
- **Revisit when:** Huma is abandoned, or breaks the contract.

### 22. Station id is position and label

_25 Nov 2026._ `east_north_label`, such as `2683328_1247916_Sunrise ZH601-1`.

- **Why:** database ids change on a rebuild; this one never does, and reads
  back into the site without a lookup.
- **Limit:** it must be percent-encoded, and is read up to 1,000 characters.
  A label over 900 characters is kept as published, and the parser warns that
  its site may not be readable by its id.

### 23. Responses cached by their content

_25 Nov 2026._ ETag from the body, reusable for 5 minutes, 304 on
revalidation, errors never cached. Lists hold at most 1,000 items, except
every current station at once, which the dataset bounds.

- **Why:** the data changes daily, so nearly every request can come from a
  cache, and the ETag changes exactly when the response does.
- **Cost:** a 304 saves the transfer, not the work.
- **Revisit when:** the work per request becomes the bottleneck.

### 24. Server-rendered pages, one per station

_26 Nov 2026._ Astro in server mode, run by Bun. Each station has
`/{language}/stations/{id}`. Every page lives under `/fr/`, `/de/`, `/it/` or
`/en/`.

- **Why:** a station can be shared and indexed, and works before the map's
  JavaScript loads.
- **Cost:** a server exposed to the internet, in the threat model.
- **Revisit when:** Bun breaks the server where Node would not.

### 25. OpenFreeMap Liberty as the base map

_26 Nov 2026._ Loaded by each browser from `tiles.openfreemap.org`. In
the dark theme, OpenFreeMap's Dark style
([decision 51](#51-a-theme-the-visitor-picks-and-a-dark-base-map)).

- **Why:** read best under 23,000 points in a comparison of six maps; no key,
  no limit, covers the border.
- **Cost:** a free service with no guarantee.
- **Revisit when:** it becomes unreliable: self-host it, or switch to
  swisstopo.

### 26. Tailwind CSS

_26 Nov 2026._ Tailwind 4; the site's colours are variables in
`web/src/styles/global.css`, light and dark.

- **Why:** one scale of sizes and colours as the site grows.
- **Cost:** long class lists; Safari 16.4, Chrome 111, Firefox 128 or later.

### 27. swisstopo for address search, from the browser

_28 Nov 2026._ The same field searches labels and, after three characters and
300 ms, addresses, postcodes and municipalities through geo.admin.ch.

- **Why:** the federal register, free, no key; called from the browser, each
  visitor counts against their own limit.
- **Cost:** what a visitor types goes to the Confederation with their IP.
- **Instead of:** a relay (one address for every visitor, against the 40/min
  limit); Nominatim (forbids search as you type).
- **Revisit when:** terms change, or more than 20,000 visitors a day search:
  swisstopo asks to be contacted first.

### 28. API docs generated from the contract

_28 Nov 2026._ The page `/{lang}/api` is built from `openapi.json`. Only its
frame is translated; examples are runnable `curl` commands.

- **Why:** the page cannot disagree with the API, and a test checks nothing is
  left out.
- **Cost:** the reference is in English on every language's page.
- **Instead of:** hand-written pages; Scalar, Redoc, Swagger UI.

### 29. Website and API on separate hostnames

_29 Nov 2026._ The website on `swisscoverage.ch`, to which
`www.swisscoverage.ch` redirects; the API on `api.swisscoverage.ch`, under
`/v1`; `mcp.swisscoverage.ch` reserved.

- **Why:** the API's address depends on nothing the website does, and each
  can be cached and moved alone.

### 30. Infomaniak Kubernetes, two small nodes

_29 Nov 2026._ Two nodes of 2 vCPU and 4 GB, shared control plane, a load
balancer. About CHF 27 a month before VAT.

- **Why:** a node can be drained while the other serves. Measured: each node
  leaves 2.4 GiB to pods, the project uses about 1 GiB.
- **Cost:** the shared control plane has no SLA. During its outage, what runs
  keeps running; deployments, failover after a crash, certificate renewal and
  moving pods off a failed node wait.
- **Instead of:** one node (downtime at each update); a dedicated control
  plane (doubles the bill).
- **Revisit when:** the MCP server arrives and needs more, or prices change.

### 31. Two database instances, backups in Switzerland

_29 Nov 2026._ A primary and a replica. Daily base backup and continuous WAL
to Infomaniak's object storage, kept 14 days.

- **Why:** a node drain cuts the API for about 30 s instead of minutes.
  Backups spare reloading the whole archive; a restore gets what was written
  up to the last archived WAL.
- **Cost:** backups stay with the cluster's provider; the archive in
  `swisscoverage-data` is the copy kept elsewhere.
- **Revisit when:** the database holds data that cannot be rebuilt: backups
  then need a copy outside Infomaniak.

### 32. Cloudflare as a plain proxy, static files cached

_29 Nov 2026._ No tunnel. Cloudflare caches what the free plan caches by
extension: static files, not pages or API responses, except the rare station
whose label ends like a file name, kept the 5 minutes its response allows.
Pages are `no-cache`, errors `no-store`. One rate limit, matched on the path
only (the free plan cannot match the hostname): 30 requests per 10 s per
address on `/v1/`.

- **Why:** the site stays reachable without Cloudflare. Caching the API waits
  for measurements.
- **Revisit when:** measurements show the cluster would gain from the cache.
- **Tiles:** the cells' tiles are left out of the rate limit, and cached as
  their `Cache-Control` says
  ([decision 49](#49-cells-tiles-a-point-per-cell-then-per-position)). (Added
  7 Dec 2026.)
- **CSV:** `.csv` is one of those extensions, so the counts over time are
  cached as a file, for the same 5 minutes
  ([decision 54](#54-counts-over-time-in-one-response-and-one-table)). (Added
  24 Dec 2026.)

### 33. Let's Encrypt at the origin, Full (strict)

_29 Nov 2026._ cert-manager, HTTP-01 challenges. The origin redirects HTTP to
HTTPS itself, except for the challenges; Cloudflare's "Always Use HTTPS"
stays off, or it would redirect the challenges too.

- **Why:** a certificate browsers trust keeps the origin usable without
  Cloudflare, with no Cloudflare token in the cluster.
- **Instead of:** Cloudflare's Origin CA; DNS-01.

### 34. Gateway API with Envoy Gateway

_29 Nov 2026._ Routes use the Gateway API, not `Ingress`, with no
vendor-specific extension. The HTTP to HTTPS redirect uses the extended
`scheme` feature: a replacement controller must support it.

- **Why:** Infomaniak ships no ingress controller, ingress-nginx is
  unmaintained, and Kubernetes recommends the Gateway API.
- **Revisit when:** Envoy Gateway is abandoned.

### 35. Database and programs: two Helm releases

_29 Nov 2026._ `database` and `swisscoverage`. Migrations run as a hook of the
second. Passwords are secrets created in the cluster, never by the charts.

- **Why:** rolling back the programs must not roll back the database, and the
  database must exist before the migrations run.
- **Revisit when:** Helm can order or partly roll back one release.

### 36. The origin accepts only Cloudflare

_29 Nov 2026._ The load balancer allows Cloudflare's address ranges only
(`deploy/cluster/public.yaml`).

- **Why:** filters at no cost, and no client can go around the rate limit by
  calling the load balancer directly. Another Cloudflare customer could still
  point a domain at the origin (see the threat model).
- **Cost:** the list must follow Cloudflare's ranges.

### 37. The Kubernetes API stays public

_30 Nov 2026._ Protected by credentials only: the maintainer's, kept locally,
and GitHub's, limited to the release `swisscoverage` and held in the
`production` environment.

- **Why:** GitHub's runner addresses are too many and change weekly.
- **Cost:** a flaw in the Kubernetes API is open to all until patched.
- **Revisit when:** the control plane can trust GitHub's OIDC tokens.

### 38. The import is watched through the public API

_30 Nov 2026._ The workflow "Import is current" checks, 45 minutes after each
scheduled import, that the API serves the last snapshot the archive's index
listed 10 minutes before that import's scheduled time (GitHub caches the
index), or a newer one, and fails (e-mailing the maintainer) when it does not.

- **Why:** one check covers every way the import can fail, with no access to
  the cluster.
- **Cost:** it learns of a failure 45 minutes late or more, and never once
  GitHub turns the schedule off, as it does in a public repository without a
  commit for 60 days. A failure of the archive itself is the archive's
  workflow's to report.
- **Cells:** at the same cutoff, it reads the delivery index too, and the
  API must serve each operator's latest workbook, as
  [decision 45](#45-each-operators-files-are-a-series-of-their-own) orders
  them, in `latestFiles` of `GET /v1/cells/files` (operator, state, SHA-256),
  or a later one the index lists now; no file for an operator without one.
  It also fails when the index holds what the import refuses from the index
  alone: a conflict, or dates out of order. An operator's latest file
  refused for its rows, or a conflict, keeps it red, as it keeps the import red, until the maintainer
  acts: `ingest -allow-drop <sha256>` once the file is checked (the cluster
  has no procedure for that run yet), or one file kept in the index. Red is
  the signal; nothing silences it.
  (Amended 7 Dec 2026.)
- **Every hour:** GitHub started the three daily runs hours late, and
  dropped most. From 1 to 7 Dec 2026, 8 runs for 21 scheduled times, 55
  minutes to 8 hours late (median 3 h 22 min), once 29 hours without a run;
  the archive's workflow, from 25 Nov, 19 runs for 36 times, 2 h 23 min to
  8 h 21 min late. So the workflow starts every hour, and each run checks
  the last import that started 45 minutes before it or more, whenever it
  runs. It costs a minute of runner a run, free in a public repository, and
  a failure that lasts e-mails once a run, up to once an hour. Instead of: a
  scheduler outside GitHub (another service to trust and keep); a run that
  waits hours on a runner for the next import (it starts as late).
  (Amended 7 Dec 2026.)
- **Revisit when:** hourly runs still leave half a day without a check.

### 39. Releases by release-please, one version

_5 Dec 2026._ One version `vX.Y.Z` for the whole repository. release-please
keeps a release pull request open with `CHANGELOG.md`, both charts' `version`
and the `swisscoverage` chart's `appVersion`; merging it tags the commit and
its images. Before 1.0, `feat` and breaking changes make a minor version, `fix`
a patch; 1.0 is a choice, written as `Release-As: 1.0.0` in a commit
([decision 42](#42-milestones-have-names-10-is-a-stable-api)).

- **Why:** commit titles are already Conventional Commits; no version is typed
  by hand, and the release is reviewed like any change.
- **Cost:** the maintainer clicks "Approve workflows to run" on each release
  pull request before merging it, so its checks run. The repository setting
  that lets the token open pull requests also lets a workflow approve one,
  harmless while no approval is required.
- **Instead of:** Changesets, semantic-release, a personal token.

### 40. A cell is its code and frequency, every row kept

_5 Dec 2026._ In an antenna database workbook, a cell is column C plus column
H. The parser returns every row, repeats included, except a row without a
position or far from Switzerland, left out with a warning.

- **Why:** the code alone repeats per frequency; choosing between differing
  repeated rows would invent what OFCOM did not say.
- **Stored** as every cell the parser returns, left-out rows counted
  ([decision 46](#46-a-files-cells-are-kept-whole-without-periods)).
- **Revisit when:** a delivery identifies cells.

### 41. Antenna files archived without personal names

_5 Dec 2026._ `scripts/delivery.sh` in `swisscoverage-data` empties the
author names and removes the save folder from each workbook, and checks that
every other part keeps its size and CRC-32. The index keeps the checksum of
the file as sent. A workbook with a part the script does not know, such as
comments, is checked by hand first.

- **Why:** the names belong to OFCOM's staff, not to the antenna data, and
  anyone can still verify the cells.
- **Revisit when:** OFCOM sends another format, or a part the script does not
  know.

### 42. Milestones have names; 1.0 is a stable API

_7 Dec 2026._ The roadmap names its milestones and orders them as Now, Next
and Later, without version numbers or dates. The maintainer releases when a
step changes what users see, or when fixes are worth shipping. 1.0 is
released when the contract's rule already in force, that `openapi.json` may
add but never remove or change, is promised on the API page, with a policy
for deprecations. The cells come before the MCP server, now that Swisscom's
and Sunrise's files are in.

- **Why:** release-please computes each number from the commits, so a number
  promised in the roadmap is soon wrong (`0.2.0` was about to ship the
  workbook parser, while the roadmap called 0.2 the MCP server). In
  semantic versioning, 1.0 says the public API is stable, not that the data
  is complete; tying it to Salt's file would make OFCOM set the date. The MCP
  server built on the API with cells answers more, and is not rewritten
  after.
- **Cost:** the roadmap no longer says which number a feature ships in; the
  changelog does, once released.
- **Instead of:** version numbers as milestones, merging release pull
  requests only at a milestone's end, 1.0 waiting on Salt's file.
- **Revisit when:** someone builds on the API and needs dates.

### 43. A cell finds its site by code, then by position

_7 Dec 2026._ A cell belongs to a public site of its file's operator whose
station code is the cell's: column C before the space. When the code is at
several positions, the nearest one on the LV95 grid wins. A position alone
never links a cell, and each link gives the distance between the two
positions. A cell has no site, checked in this order, when its code is
empty, when no public site has its code, when the nearest is more than 100 m
away, or when two are equally near. It is kept, and the API says which of
these it is.

- **Why:** the code is OFCOM's own word on which station a cell belongs to;
  the position only tells apart the points of one code. Measured with the
  files of 4 Dec 2026 and the public file of 6 Dec:

  | Cells                           | Swisscom (116,412) | Sunrise (60,525) |
  | ------------------------------- | ------------------ | ---------------- |
  | Same code, same position        | 86.0 %             | 94.8 %           |
  | Same code, within 2 m           | 96.2 %             | 95.2 %           |
  | Same code, within 100 m         | 96.4 %             | 95.6 %           |
  | No public site has the code     | 3.6 %              | 4.1 %            |
  | Public sites given cells, 100 m | 98.9 %             | 97.1 %           |

  The gap between the first two lines is a metre or two: between 23 Nov and
  6 Dec 2026, the public file moved about 2,700 Swisscom sites by one or two
  metres. Beyond 2 m, the cells are likely on masts the public file does not
  show (it gives one point per site). 100 m is how far apart the public file
  itself places the points of one code: for 290 of the 307 Sunrise codes
  found at several positions. Cells whose code is missing are mostly indoor,
  tunnel and femtocells; 3 Swisscom and 54 Sunrise cells are equally near two
  points.
- **Instead of:** the exact position only (a shift of a metre or two takes a
  quarter of Swisscom's sites); the nearest site whatever its code (29 groups of
  Swisscom cells stand nearer another code's site than their own); a wider
  bound (250 m would add 57 Sunrise cells and 2 sites, at distances the public
  file rarely puts between points of one code; the 28 next are 681 m to 4.8 km
  away: a site that moved, or another one).
- **Revisit when:** a delivery or the public file gives an identifier both
  share.

### 44. Cells are linked to sites when read

_7 Dec 2026._ The import stores no link between a cell and a site. The API
applies [decision 43](#43-a-cell-finds-its-site-by-code-then-by-position)
when it reads, between the latest file of each operator and the latest
snapshot, and says which snapshot it used.

- **Why:** a site is its label and its position
  ([decision 11](#11-a-site-is-its-label-and-its-position)), and the two files
  change on their own calendars. The first operators' files describe 2 Sep and
  12 Oct 2026, before the archive's first snapshot (23 Nov): no site period of
  their date exists, so a stored link would be to whichever snapshot was
  loaded when the import ran. Between 23 Nov and 6 Dec, a shift of a metre or
  two ended about 2,700 Swisscom sites and started new ones: links stored on 23
  Nov would point about 11,800 cells at ended sites, and correcting them
  rewrites rows the import may only add to
  ([decision 19](#19-the-import-only-moves-forward-and-trusts-nothing)).
  Linked when read, files and snapshots load in any order relative to each
  other.
- **Cost:** each read joins cells to sites, by operator and code, which an
  index makes a lookup, then by distance.
- **Instead of:** a link stored with each cell; a link per cell and snapshot
  (177,000 rows a day).
- **Revisit when:** the join is too slow for a request.

### 45. Each operator's files are a series of their own

_7 Dec 2026._ The import reads the lines of the delivery index whose content
is `cells`, the others (OFCOM's guide) left aside. An operator's latest file
is the one with the latest state date, then the latest day received. Within a
run, an operator's new files load in that order, each whole and in one
transaction. A file older than one already loaded is kept as history: since
nothing is stored as differences, a late file rewrites nothing. Each is
checked like a snapshot
([decision 19](#19-the-import-only-moves-forward-and-trusts-nothing)): its
checksum before it is parsed; the parser's rows, left-out ones included,
against the index's; a state date not after the day received, and that day
not more than a day ahead.

- **Same file again:** lines with the same operator, state and SHA-256, of
  the archived copy or of the file as sent, are one file, received on the
  earliest of their days, whatever the days. This is settled before anything
  else.
- **Same state, other content:** received later, it is a correction, and
  becomes the latest.
- **Conflicts:** two files of one operator, state and day received, or one
  SHA-256 under two operators or states. The import loads neither that is not
  loaded yet, and fails naming both, until the maintainer keeps one in the
  index. Keeping the one not loaded means reloading the archive.
- **No file for an operator:** a delivery without it leaves that operator's
  cells as they are. A delivery is what was asked for, not a full list.
- **Operator:** the index gives the file's operator. A cell the parser
  returns naming another known operator in column G refuses the file; an
  unknown one keeps the cell, with the parser's warning, and so does a blank
  one.
- **A sudden drop:** a file is refused when its rows are less than half those of
  its baseline: among the lines above it in the index, leave out any in conflict
  with another line above it; of those left of the same operator that come
  before it by state, then day received, the latest by state, then day received.
  The index grows at its end, in order of day received (the archive reader
  checks the order), so a line added there never changes it. A line put above
  others, to settle a conflict or for a file archived late under its earlier
  day, may change the baseline of the files below it: such a file may then need
  the allowance below, by its own SHA-256. A file is refused too when the parser
  returns as cells less than half of its rows. Both read only the archive, so a
  rebuild decides the same, whatever was loaded before. A person allows such a
  file by naming its SHA-256 to `ingest -allow-drop`, which names a snapshot by
  its publication time; a rebuild needs the same allowance.
- **A refusal** stops that file only. The import loads everything else, then
  fails, naming it.
- **Why:** each file is the state of one operator's network on its date,
  whatever day it arrives, and the first two were 40 days apart. OFCOM sends
  what is asked, operator by operator, every 3 to 6 months.
- **Instead of:** ordering by day received (a late file of an older state
  would replace a newer one); one series for all operators (Sunrise's file of
  2 Sep would end Swisscom's of 12 Oct); refusing an older file, as for
  snapshots (it would cost a rebuild, to protect nothing).
- **Revisit when:** OFCOM delivers every operator at once, on a schedule.

### 46. A file's cells are kept whole, without periods

_7 Dec 2026._ The database keeps each file it loads, and each cell the parser
returns from it, repeats included, with its row number in the sheet. Rows the
parser leaves out
([decision 40](#40-a-cell-is-its-code-and-frequency-every-row-kept)) are
counted, not stored. An operator's cells are those of its latest file. How two
files are compared is step 8's to decide.

- **Why:** periods need an identity, and cells have none that is unique: code
  plus frequency still repeats (74 identical rows, 113 pairs that differ).
  Periods would mean choosing between rows, which decision 40 refuses. And
  [decision 18](#18-history-as-periods-between-snapshots)'s reason does not
  hold: about 177,000 rows per delivery, every few months, is under a million
  a year, against 8 million for sites kept day by day.
- **Instead of:** periods per code and frequency, as for sites.
- **Revisit when:** files arrive monthly or more often, or a delivery
  identifies cells.

### 47. Cells in the API: per station, by area, per file

_7 Dec 2026._ Step 14 adds three endpoints. The stations' endpoints do not
change.

| Endpoint                      | Returns                                                                                                 |
| ----------------------------- | ------------------------------------------------------------------------------------------------------- |
| `GET /v1/stations/{id}/cells` | The station's cells, each with its values, its distance to the station's position, its file and row     |
| `GET /v1/cells/search`        | Cells whose own position is in a box or around a point, by band, operator, technology and kind          |
| `GET /v1/cells/files`         | The files loaded, latest state first, by operator: name, state date, day received, rows, cells, SHA-256 |

- **Every response** carries the antenna database's attribution
  ([data-sources.md](data-sources.md#ofcom-antenna-database)) and, for each of
  the three operators whose files are asked for (Swisscom, Sunrise, Salt),
  its latest file with its date, or none. One that links cells to sites also
  gives the snapshot it used.
- **A cell** gives its file's name, state date and day received, and its row.
  In the search, it also gives its station's id and distance, or why it has
  none.
- **Lists** are bounded and validated as the others are: `limit` up to 1,000,
  `offset`, `total`. Cells come by operator, then row in their file, and
  around a point nearest first, then so; files by operator, then latest state
  and day received first.
- **Edge cases:** an unknown station answers 404, as its page does; a station
  the latest snapshot no longer has, an empty list. Before the first
  snapshot, the two endpoints that link answer 503. Before the first file,
  every list is empty and every operator has none.
- **Why:** a station's page needs its cells in one request; others need cells
  by area and band without the map; and the rule for the cells
  ([roadmap](roadmap.md#rule-for-the-cells)) asks every answer that
  shows cells to say whose are missing. A cell has no id of its own
  ([decision 40](#40-a-cell-is-its-code-and-frequency-every-row-kept)): its
  file and row name it.
- **Instead of:** cells inside `GET /v1/stations/{id}` (every station request
  would carry them); cells in the map's payload of stations.

### 48. Vector tiles move to the map's step

_7 Dec 2026._ The cells' vector tiles move from step 14 to the start of step
15. Step 14 serves cells as JSON. The stations' payload stays as
[decision 12](#12-one-payload-of-stations-vector-tiles-later) says.

- **Why:** the map is their only client, and what a tile holds (bands per
  site, beams) follows from how the map draws it. Built first, they would fix
  a format nobody reads. One payload is no option: the 177,000 cells as compact
  GeoJSON points with six properties (station id, operator, band, technology,
  azimuth, height) make about 39 MB, seven times the stations'.
- **Revisit when:** another client than the map asks for tiles.
- **Done:** what a tile holds is
  [decision 49](#49-cells-tiles-a-point-per-cell-then-per-position).
  (Added 7 Dec 2026.)

### 49. Cells' tiles: a point per cell, then per position

_7 Dec 2026._ `GET /v1/cells/tiles/{z}/{x}/{y}` serves the cells of each
operator's latest file as Mapbox Vector Tiles, in the Web Mercator grid,
built by PostGIS (`ST_AsMVT`) in one read-only transaction, from zoom 6 to
14. A map draws zoom 14's tiles larger beyond it. Each tile holds the points
within 64 units of its edges (of 4096), so a beam drawn near an edge is not
cut off.

| Zoom  | Layer       | One point per                       | Properties                                                                                                                            |
| ----- | ----------- | ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| 12–14 | `cells`     | cell, at its own position           | `operator`, `file`, `received`, `row`, `band`, `technology`, `azimuth`, `kind`, and `stationId` or `noStation`                        |
| 6–11  | `positions` | operator, station code and position | `operator`, `file`, `received`, `cells` (how many), `band700`…`band3600` and `technology2G`…`technology5G` if any has it, `noStation` |

A value a cell lacks is left out. `file` and `received` name the file: a
correction of the same state keeps its name. Below zoom 6 there is no tile.
The map asks for none below zoom 9: up to zoom 8 it shows its stations,
clustered, and the cells from zoom 9 (see below).

- **Why points, one per cell:** the map draws a beam from a point and its
  azimuth, and filters by band, technology and operator with MapLibre's
  expressions, without another request. The file and row name the cell
  ([decision 47](#47-cells-in-the-api-per-station-by-area-per-file)), and
  `stationId` is the station's identifier, so a sheet per antenna needs one
  request: its station's cells, or a search around its position for those
  without one. Grouping cells by azimuth would decide which rows are one
  antenna, which the file does not say
  ([decision 40](#40-a-cell-is-its-code-and-frequency-every-row-kept)).
- **Why positions below zoom 12:** the cells there make tiles too large, and
  beams are too small to see. Grouped by code too, since a cell's site
  depends on its code
  ([decision 43](#43-a-cell-finds-its-site-by-code-then-by-position)): the
  points keep why they have no station, so the map can mark them at any
  zoom. A band and a technology there may be those of two cells: a filter
  on both is exact from zoom 12.
- **Measured** with the files of 4 Dec 2026 (176,937 cells at 17,780
  positions, 35,315 azimuths at a position) and the snapshot of 6 Dec, on a
  laptop: the densest tile of each zoom, uncompressed, gzip as the API sends
  it, and the time of a request.

  | Zoom | Features | Bytes   | Gzip    | Time         |
  | ---- | -------- | ------- | ------- | ------------ |
  | 6    | 18,668   | 589,561 | 134,735 | 0.8 to 1.7 s |
  | 7    | 7,094    | 224,216 | 56,666  | 298 ms       |
  | 8    | 5,436    | 170,883 | 41,974  | 225 ms       |
  | 10   | 2,772    | 86,036  | 22,209  | 103 ms       |
  | 11   | 1,628    | 49,409  | 13,215  | 59 ms        |
  | 12   | 5,885    | 266,669 | 68,623  | 145 ms       |
  | 13   | 3,255    | 148,995 | 39,672  | 79 ms        |
  | 14   | 1,658    | 76,766  | 22,001  | 37 ms        |

  Cells from zoom 11 would make about 450 KB (125 KB gzipped); with the
  stations' identifiers, the positions would weigh about twice as much. Zoom
  6 holds the whole country: one tile, the heaviest work, far under the 10 s
  a statement may take. The API makes two tiles below zoom 12 at a time, and
  the others wait their turn, within the request's 20 s: repeated, they take
  two of the pool's connections at most, not those the other answers and the
  readiness probe need.
- **The map from zoom 9:** MapLibre groups the stations, up to zoom 8, but
  cannot group the points of vector tiles. Drawn from zoom 6, the cells put
  thousands of points around the stations' black groups. The map loads and
  draws the cells from the zoom after the groups end, one constant in
  `web/src/map/cellLayers.ts`, and below it the legend says to zoom in. The
  API still serves zooms 6 to 14, for other maps. Measured on 8 Dec 2026
  with the same files, on the local API: every tile of the map's bounds
  (`tileBounds`), asked one after the other, gzipped, and the requests'
  time summed. Together, the tiles of a zoom hold every cell, so the sum
  hardly changes.

  | Zoom | Tiles | Gzip   | Time, summed | Slowest tile |
  | ---- | ----- | ------ | ------------ | ------------ |
  | 6    | 1     | 135 KB | 2.8 s        | 2.8 s        |
  | 7    | 4     | 155 KB | 3.0 s        | 1.1 s        |
  | 8    | 16    | 161 KB | 3.0 s        | 783 ms       |
  | 9    | 48    | 175 KB | 3.1 s        | 574 ms       |
  | 10   | 165   | 205 KB | 3.5 s        | 390 ms       |

  In a browser 1920 by 873 pixels, opening the map (zoom 7.6) loaded 4
  tiles, 155 KB gzipped, and zooming to 9 brought it to 31 tiles, 452 KB.
  With the cells from zoom 9, the same steps load no tile up to zoom 8.99,
  then 15 tiles, 136 KB. For scale, `GET /v1/stations` is 655 KB gzipped. Instead of:
  grouping the cells in the browser (MapLibre groups GeoJSON only: every
  cell at once, which the tiles avoid); stopping the stations' groups at
  zoom 5 (thousands of station points over a country-wide view).
  (Amended 8 Dec 2026.)
- **Where the rest comes from:** a tile cannot say which operators have no
  file. `GET /v1/cells/files` does, with the file each operator's cells come
  from; each feature's `file` and `received` show when a tile and that
  answer differ, for the 5 minutes both may be cached. Two headers, which
  browsers may read, say what the body cannot: `Attribution`, the credit
  (the antenna database for the cells, the public file for the stations
  they are linked to), and `Snapshot`, the snapshot whose sites they were
  linked to, as [decision 44](#44-cells-are-linked-to-sites-when-read)
  asks. No TileJSON:
  it would need the API to know its public address, and the website builds
  the tiles' address from `SWISSCOVERAGE_API_URL` and the contract's path,
  as for every call.
- **Caching** as for every answer
  ([decision 23](#23-responses-cached-by-their-content)): ETag, 5 minutes,
  errors never cached, gzip. A tile is always the same bytes for the same
  data: its features come in a set order. The ETag follows those bytes
  only: a new snapshot may leave a tile as it was, and its 304 then gives
  the new `Snapshot`. Before the first snapshot, 503; without cells, an
  empty tile.
- **Before the map uses them (step 15):** a map loads a dozen tiles per view,
  and more while it moves, past Cloudflare's 30 requests per 10 s on `/v1/`
  ([decision 32](#32-cloudflare-as-a-plain-proxy-static-files-cached)). The
  path has no file extension, so Cloudflare caches no tile. Before the map
  calls them, the maintainer leaves `/v1/cells/tiles/` out of that rate limit
  and lets Cloudflare cache it as its `Cache-Control` says, and
  `deploy/cluster/README.md` says so. Done on 7 Dec 2026, before the map
  called them. (Added 7 Dec 2026.)
- **Instead of:** one feature per azimuth or per site and band (fewer
  features, but it groups rows the file does not group); tiles from zoom 0
  (Switzerland is in one tile up to zoom 6); `.mvt` at the end of the path
  (Go's router reads a segment whole); tiles built ahead of time (a job and
  a store for tiles that change every few months, and a second path to the
  data); a schema for the body (it is bytes: OpenAPI 3.1 gives none).
- **Measured again** on 12 Dec 2026, with Salt's file and Sunrise's of 12
  Oct (249,228 cells), on the same laptop, as above: the densest tile of
  each zoom, gzipped, and every tile of the map's bounds for zooms 6 to 11.

  | Zoom | Densest, gzip | Its time | Tiles | Gzip, all | Time, summed |
  | ---- | ------------- | -------- | ----- | --------- | ------------ |
  | 6    | 184 KB        | 4.5 s    | 1     | 184 KB    | 4.5 s        |
  | 7    | 78 KB         | 1.7 s    | 4     | 210 KB    | 4.7 s        |
  | 8    | 56 KB         | 1.2 s    | 16    | 219 KB    | 4.7 s        |
  | 9    | 42 KB         | 839 ms   | 48    | 236 KB    | 4.8 s        |
  | 10   | 30 KB         | 597 ms   | 165   | 270 KB    | 5.3 s        |
  | 11   | 17 KB         | 320 ms   | 630   | 375 KB    | 6.6 s        |
  | 12   | 98 KB         | 783 ms   |       |           |              |
  | 13   | 55 KB         | 431 ms   |       |           |              |
  | 14   | 28 KB         | 187 ms   |       |           |              |

  About 40 % more bytes than with two operators, and no tile near 500 KB.
  Zoom 6, the whole country in one tile, is the slowest: 4.4 s, against 2.8 s
  before, under half the 10 s a statement may take; the map asks for none
  below zoom 9. (Added 12 Dec
  2026.)
- **Revisit when:** a tile passes 500 KB gzipped, zoom 6 takes more than 5 s,
  or the database time of tiles shows in the API's load.

### 50. The map draws a sector per direction

_8 Dec 2026._ From zoom 12, the map draws a sector per station and azimuth:
a direction, where some of the station's cells point. It is in the
operator's colour, translucent with an outline, from the station's point.
Every sector has the same width and length; the legend says they show where
the cells point, not how far they reach. Cells without a station get a
sector per position and azimuth, white inside (near black in the dark
theme, [decision 51](#51-a-theme-the-visitor-picks-and-a-dark-base-map));
cells without an azimuth, a dot. The browser groups the cells of the tiles it has loaded, those the
filters keep, each time a tile arrives, the map moves or a filter changes.
The tiles stay as
[decision 49](#49-cells-tiles-a-point-per-cell-then-per-position) says. A
station's sheet draws the same sectors on a rose of its directions; choosing
one, there or on the map, lists only its cells.

A sector is 60 m long on the ground, as the map's features are: zooming
out draws it shorter rather than over its neighbours. On the screen it is
never shorter than 14 pixels, where its direction can still be read (up to
zoom 13.6, where it is longer on the ground), nor longer than 96 (from zoom
16.4, where it is shorter). The stations' points, and the ring around an
open one, are smaller where the sectors are short, so as not to hide them.
(Added 9 Dec 2026.)

- **Why a length on the ground:** drawn at nearly the same size on the
  screen at every zoom, the sectors of a city such as Neuchâtel covered each
  other at zoom 13. At the same length on the ground, from zoom 13.6 to
  16.4, two sectors that do not touch at one zoom touch at no other. The
  length says nothing of how far the cells reach.
- **Why:** a wedge per cell, coloured and sized by band, stacked the cells of
  one direction into a rainbow where neither the operator nor the direction
  could be read. A direction is a value of the file (column L) shared by
  cells, not an antenna: the file says neither which cells share one nor how
  wide a beam is ([decision 40](#40-a-cell-is-its-code-and-frequency-every-row-kept)),
  so the sector's width means nothing, and bands and technologies move to
  the filters and the sheet.
- **Why in the browser:** grouping only the cells the filters keep, a filter
  by band or technology stays exact, which a layer of directions in the
  tiles could not promise (as positions cannot below zoom 12), and the API's
  contract does not change. Measured in Chrome on a laptop, over Zürich, at
  the densest view: zoom 12, 19,928 cells read from the tiles (those near two
  tiles' edges twice) into 4,197 directions in 48 ms, 36 of them MapLibre
  reading the tiles; zoom 14, 5,779 cells into 1,486 directions in 15 ms. A
  station's directions start at its point, so that grouping reads no cell's
  position, which halves the time; its cells are within 100 m of it
  ([decision 43](#43-a-cell-finds-its-site-by-code-then-by-position)),
  most at the same place, and its page gives each one's distance.
- **Instead of:** a feature per direction in the tiles (an addition to the
  contract, and filters by band or technology no longer exact); a sector per
  cell; sectors sized or coloured by band.
- **The stations' filters:** a station's cells follow its point. Those of a
  station the filters hide, by type, power class or any other, hide with it:
  while a filter hides stations, a cell shows only when its `stationId` is
  among those shown, when the map groups the cells and in the layer of dots;
  until the stations are loaded, none is. A
  type or a power class is a station's, so cells without a station hide while
  either is filtered. Below zoom 12 a place does not name its station: only
  places without one hide, and the legend says the others do not follow
  these filters. (Added 8 Dec 2026.)
- **Revisit when:** grouping takes more than 100 ms on a phone, or Salt's
  file arrives (measure again), or a delivery gives beam widths.

### 51. A theme the visitor picks, and a dark base map

_8 Dec 2026._ The site follows the system's light or dark mode, unless the
visitor picks Light or Dark in the menu of the pages; "System" returns to
the system's. The choice stays in the browser's `localStorage`, which a
script at the top of each page reads before the page is drawn. In the dark
theme the base map is OpenFreeMap's Dark style, retouched in the browser
(`web/src/map/baseMapStyle.ts`): lighter water, glaciers, buildings, roads,
railways, borders and names, and Liberty's relief up to zoom 7. The map's
own colours follow: its groups of stations, the outline of the open ones,
and the inside of hollow cells. When the theme changes, from the menu or
the system, the base map changes under the stations and cells, without
reloading, and the view stays.

- **Why:** at night the page turned dark and the map stayed a bright
  rectangle. Dark comes from the same publisher, tiles, sprites and fonts
  as Liberty: no new source, the same credit. As published, its water,
  roads and borders are a few shades from its black background: under the
  stations' groups, Switzerland could not be made out.
- **Why `localStorage`:** the site sets no cookies, and the server does not
  need the choice. The cost is a script in each page's head; without
  scripts, the menu is hidden and the site follows the system.
- **Instead of:** Liberty recoloured in the browser (the same detail, but
  every colour to choose and keep up); OpenFreeMap's Fiord (its blue
  background mixes with Swisscom's blue); a CSS filter inverting the map
  (it inverts the operators' colours too).
- **Revisit when:** OpenFreeMap reworks the Dark style (the retouch names
  its layers: one renamed keeps its own colours), or the base map is
  self-hosted ([decision 25](#25-openfreemap-liberty-as-the-base-map)).

### 52. Changes between two days, moves recognised

_22 Dec 2026._ `GET /v1/changes` gives every site that differs between two
days, as GeoJSON, with what was published before and after;
`GET /v1/changes/counts` gives the totals, per operator too. A day is one in
Switzerland and stands for the last snapshot published that day or before.
Only the two snapshots are compared.

A site that left one position and one that arrived at another are given as one
that **moved** when they have the same label, are at most 100 m apart on the
LV95 grid, and are each the nearest of the other's candidates. When two are
equally near, both stay as they are: the file does not say which it is.

- **Why moves:** a site is its label and its position
  ([decision 11](#11-a-site-is-its-label-and-its-position)), so a corrected
  position reads as a removal and an addition. From 23 Nov to 21 Dec 2026,
  2,922 sites disappeared and 3,033 appeared; 2,756 of each are moves, half
  of them by 1 m, nearly all on 1 Dec. That leaves 166 and 277. A map without
  moves would show thousands of deployments that never happened.
- **Why 100 m:** the distance of
  [decision 43](#43-a-cell-finds-its-site-by-code-then-by-position). The
  choice weighs little: 50 m gives 2,754 moves, 200 m gives 2,758.
- **When read, not stored:** the periods stay what the file said, and the rule
  can change without rebuilding the database.
- **Sites only:** cells have no periods
  ([decision 46](#46-a-files-cells-are-kept-whole-without-periods)).
- **Not paginated:** the map needs them all, and the dataset bounds them. That
  month is 2 MB, 200 KB gzipped, in 0.25 s on a laptop, half the time of
  every station.
- **Instead of:** every change along the way, which counts a site that left
  and came back twice; days in UTC, which in summer would put a file
  published at 22:01 UTC, as OFCOM's are, a day before the site's dates.
- **Revisit when:** a response takes longer than the list of stations.

### 53. What changed has a page of its own

_24 Dec 2026._ `/{language}/changes` shows what changed between two days, from
the endpoints of [decision 52](#52-changes-between-two-days-moves-recognised):
the totals, a map and a list. It opens on the last 30 days. The address holds
the period (`from`, `to`), the filters (`change`, `operator`) and the map's
position.

Sites are in four groups: appeared, disappeared, changed, and only moved. One
that moved and has another value that differs counts as changed. Those that
only moved are counted, and hidden until asked for.

- **Why a page:** the map of every station already carries its search, five
  filters, the cells and a sheet; a second meaning for its points would
  complicate them all. A page has an address to share.
- **Why hide the moves:** from 23 Nov to 23 Dec 2026, 2,634 sites only moved,
  by 1 m for half of them, against 296 that appeared, 170 that disappeared and
  551 that changed. They would cover the rest.
- **Server and browser:** the server renders the period and the totals, so
  that they show without JavaScript, and brings a day the archive does not
  hold back to its nearest. The browser asks for the changes themselves.
- **The list follows the map:** it holds the sites in view, 50 at a time, so
  that zooming in on a place answers "what changed here", and everything the
  map shows can be read as text.
- **Symbols, not the operators' colours:** the point here is the change. Each
  group has a colour and a shape, told apart without seeing colours well.
- **Instead of:** a mode of the main map; groups of points when zoomed out,
  which would hide the kinds of change.
- **Revisit when:** a period holds so many changes that the points hide each
  other.

### 54. Counts over time, in one response and one table

_24 Dec 2026._ `GET /v1/stations/counts/history` gives the number of sites of
every snapshot, the oldest first: in all, per operator, per technology, and
per technology of each operator. `GET /v1/stations/counts/history.csv` gives
the same as a table: one line per snapshot and operator, after a line `all`,
and one column per technology.

- **Computed from the periods, not stored:** each snapshot's sites are the
  previous one's, plus the periods that start with it, minus those that end.
  Adding these up reads each period once, instead of every site of every
  snapshot: 0.03 s for 30 snapshots on a laptop. It needs no migration.
- **Everything at once:** the charts per operator, per technology and of one
  within the other share one request and one file. A month is 35 KB, 3 KB
  gzipped; ten years would be about 4 MB, less than every station.
- **A path for the CSV:** a link that downloads, with a name, without a header
  to set or a parameter to know.
- **The credit in a column:** a saved file loses its headers, and a comment
  line would break the programs that read it.
- **Sites, not cells:** the antenna files come every few months, and not on the
  same days for each operator
  ([decision 45](#45-each-operators-files-are-a-series-of-their-own)).
- **Instead of:** a table of counts filled by the import, a second truth to
  keep right; a line per operator and technology, which a spreadsheet must
  pivot before it draws anything.
- **Revisit when:** the response takes longer than the list of stations.

### 55. Charts draw the change since the first day

_25 Dec 2026._ `/{lang}/statistics` shows the number of sites per operator and
per technology over time, from the API's counts
([decision 54](#54-counts-over-time-in-one-response-and-one-table)): two
charts, a table and the file to download.

- **The difference, not the total:** in the first month, the totals moved by
  less than 2 %. Drawn from zero, every line is flat; drawn on a cut axis, a
  small change looks large. Each line starts at zero on the archive's first
  day, and the totals stand above it as numbers.
- **Steps, not slopes:** a number holds until the next snapshot. A slope
  between two of them would draw values nobody published.
- **Values above the chart, not in a bubble:** they show the latest day, then
  the day under the pointer, the finger or the keyboard. Nothing covers the
  lines, and a phone shows as much as a computer.
- **Each chart limits itself to one value of the other:** the operators to a
  technology, the technologies to an operator, in the address
  (`?technology=5G&operator=salt`).
- **Rendered on the server:** the numbers, the lines, the limits and the table
  work without JavaScript, which only adds reading another day.
- **One file for both charts:** the API's CSV holds every line they can draw;
  a sentence under each chart names its column and lines. The table shows the
  latest 31 snapshots.
- **Technologies have one hue, light to dark:** they are an order, and the
  operators keep their colours to themselves.
- **The pages fold into a menu under 60rem wide:** with a fifth link, the
  navigation wrapped there and covered the base map's credits.
- **Instead of:** a chart library, for two charts of steps; a chart per
  operator and technology, twenty of them, most of them flat.
- **Revisit when:** the archive passes a year, and a period must be chosen.

### 56. Cells per operator, from each one's latest file

_25 Dec 2026._ `GET /v1/cells/counts` gives how many cells the latest file of
Swisscom, Sunrise and Salt holds, in all and per technology, and
`GET /v1/cells/counts.csv` the same as a table. The page of statistics opens
with them: a bar per operator, divided by technology.

- **Cells, not antennas:** a row is one frequency in one direction
  ([decision 40](#40-a-cell-is-its-code-and-frequency-every-row-kept)), and no
  column says which rows share an antenna. The page says so rather than
  estimate one.
- **A day, not a chart over time:** files come every 3 to 6 months, operator by
  operator ([decision 45](#45-each-operators-files-are-a-series-of-their-own)).
  Each number stands with its file's day.
- **Every row counts,** those a file repeats included, as the parser keeps
  them.
- **A missing file is unknown, not zero:** the API gives `null` and no
  technology, the CSV empty values, and the page says it.
- **The file's operator,** not the row's, as everywhere cells are shown.
- **Counted when read:** about 0.05 s on a laptop, for 249,228 cells. It needs
  no migration. Each web server asks for two at a time, as for comparisons.
- **Instead of:** the totals `GET /v1/cells/files` already gives, without the
  technologies; numbers stored by the import, a second truth to keep right.
- **Revisit when:** each operator has several files, or counting takes longer
  than comparing two days.

### 57. Every station as a table, in one file

_30 Dec 2026._ `GET /v1/stations.csv` gives every site of the latest snapshot,
one per line, with all that the snapshot publishes about it. The page of
statistics ends with a link to it.

- **All the fields,** unlike the map's GeoJSON (`GET /v1/stations`), which
  holds what the map filters on: a reader of a file has no second request to
  make. The values are those of `GET /v1/stations/{id}`.
- **What is not published is empty,** never `false` nor zero: OFCOM leaves out
  the permit of about 3,800 sites. A type or a power class not published stays
  `unknown`, the API's own word for it: the type of 94 sites.
- **Technologies in one column,** separated by spaces, as the file lists them.
  A column each, with true or false, would say "no 5G" where the file only
  lists nothing that is recognised.
- **Every line carries its snapshot and the credit,** as in the other tables
  ([decision 54](#54-counts-over-time-in-one-response-and-one-table)).
- **A label that starts like a formula is made text:** labels are the first
  text of the source in a table. One that starts with `=`, `+`, `-`, `@`, a tab
  or a line break gets an apostrophe before it, and `id` still ends with the
  label as published. No label did on 23 Dec 2026. This holds when the file is
  read with its commas: a program that splits lines on semicolons could still
  find a formula inside a label.
- **Built when asked,** like the GeoJSON and at the same cost: 0.23 s on a
  laptop for 22,903 sites, 7.2 MB, 1 MB gzipped.
- **Instead of:** a file written by the import, which needs a place to store
  it; Excel or GeoPackage, which need a library, while spreadsheets and
  mapping software open CSV; past days, which nobody has asked for.
- **The cells** are ten times the lines, too many to build in memory for each
  request: [decision 58](#58-every-cell-as-a-table-made-once-and-shared).
- **Revisit when:** eight downloads at once come near the API's memory: they
  take 368 MB of 512. The way the cells are kept would fit them too.

### 58. Every cell as a table, made once and shared

_30 Dec 2026._ `GET /v1/cells.csv` gives every cell of the latest file of
Swisscom, Sunrise and Salt, one per line, with all its values and its station:
249,228 lines, 132 MB, 17 MB gzipped. The page of statistics links to it.

- **Made once, kept gzipped, sent to all:** the first request has the file
  made, and every other one shares it, until a snapshot or an antenna file is
  loaded. Reading takes a batch of 1,000 cells at a time, in one transaction,
  and each line is compressed as it is written. A client that does not accept
  gzip gets the file decompressed as it reads.
- **Measured on a laptop:** 5 s to make, then sent at once. The API's memory
  peaks at 108 MB for one download, 126 MB for twenty at once, compressed or
  not, against 368 MB for eight of every station.
- **A slow client holds no connection to the database,** only its own: the
  file is whole before its first byte leaves. For the same reason an error
  while reading answers 500, never half a file. A transfer cut short does not
  look whole either: `Content-Length` announces the length, and the client
  reports an error.
- **Made apart from the requests,** within 2 minutes, one at a time. A request
  waits its usual 20 s, then answers 503, and the file is there for the next.
- **Each line names its file:** operator, name, state and day received, which
  with the row identify the cell. The files' checksums are in
  `GET /v1/cells/files`: 16 MB more here for nothing.
- **Linked to the stations,** as in `GET /v1/cells/search`: `station_id` is the
  `id` of a line of `stations.csv`, or `no_station` says why there is none. So
  each line carries the snapshot and both credits, and the answer is 503 before
  the first snapshot. `cell_site` runs once per code and position, not per
  cell, which brought the file from about 10 s to 5 s.
- **An operator without a file has a line,** the first ones, with only its name
  and the credit, as in the counts
  ([decision 56](#56-cells-per-operator-from-each-ones-latest-file)): the file
  itself says whose cells are missing.
- **Text that starts like a formula gets an apostrophe,** as for the stations'
  labels, with the same limit. Here it happens: 3,051 of Swisscom's cell codes
  start with `-`, such as `-C`, which a spreadsheet shows as an error.
- **No character is lost:** Go's CSV writer drops a carriage return inside a
  value when it ends lines as RFC 4180 asks, so the tables are written by a
  dozen lines of our own. No cell held one on 30 Dec 2026, and the other files
  did not change by a byte.
- **Instead of:** sending the lines as the database gives them, which holds a
  connection as long as the slowest client, breaks the ETag, and finds an error
  too late to say so; pages of the database sent one by one, which an import
  could change midway; a file written by the import, which needs a place to
  store it.
- **Cost:** 17 MB kept by each API server, 34 while one replaces the other, and
  the first request after an import waits. A database emptied and loaded again
  with the same files is not noticed until the next snapshot, or a restart.
- **Revisit when:** the file takes nearly 20 s to make in the cluster, or a
  client over a slow line cannot receive it within the 2 minutes a response may
  take, about 1.2 Mbit/s gzipped.

### 59. Cantons and municipalities, from the position

_30 Dec 2026._ A site is in the municipality, and so in the canton, whose
outline in swisstopo's swissBOUNDARIES3D holds its published position
([source](data-sources.md#municipal-and-cantonal-boundaries-swisstopo)).
`GET /v1/stations/counts/cantons` and
`GET /v1/stations/counts/municipalities?canton=BE` count the sites of the latest
snapshot, per operator and technology; each has a table, `.csv`. The page of
statistics lists the cantons, and the municipalities of the one chosen.

- **No site is lost, or guessed:** one in no outline is outside Switzerland, and
  counts apart. On 23 Dec 2026, 48 of 22,903: 23 in Liechtenstein, the others
  just across the border. The cantons and they add up to the snapshot's sites.
  A site on the line between two municipalities counts in the one of the lower
  number; none was.
- **A lake is listed by its name:** it is in a canton and in no municipality.
  One site stands in such a place, on the lake of Thun.
- **The boundaries are a file in the program,** loaded by `migrate` before the
  API starts. Nothing is downloaded, and every copy of a version counts alike.
  A new edition is a pull request, once a year. The database holds the latest
  edition loaded: a program rolled back leaves it.
- **Outlines as published, to the centimetre:** simplified ones would move sites
  near a border into the next municipality. At a decimetre, one site already
  fell on a line.
- **Found when read, then kept in the API's memory** until another snapshot or
  edition: finding every site takes 0.6 to 2 s on a laptop. Instead of a column
  filled by the import, which a program rolled back would leave empty.
- **The latest snapshot only:** counts over time would need every past site
  located, with the municipalities of which year? Nobody has asked.
- **Instead of:** column Q of the antenna database, which three operators fill,
  with errors; downloading the boundaries in the import, one more server to
  trust and to reach; a map coloured by canton, which shows their area first.
- **Revisit when:** finding the sites takes more than 5 s in production, or the
  file changes several times a year.
