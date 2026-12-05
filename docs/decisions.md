# Decisions

Why swisscoverage is built the way it is. Each entry says what was decided,
why, what was rejected, and what would make us change our mind.
[architecture.md](architecture.md) describes the result;
[roadmap.md](roadmap.md) gives the order of work.

To change a decision, open a pull request that edits its entry and the pages
that depend on it. To add one, append it: entries are never renumbered.

Unless noted otherwise, entries were accepted on 24 November 2026.

## Context

Three facts shaped most choices:

- **The data is small and changes once a day.** About 23,000 sites today, and
  on the order of 200,000 cells once the detailed data arrives. No language or
  framework considered here would be limited by the load. What limits a service
  like this one is the database and the cache.
- **The project has one maintainer** and is meant to run for years. What costs
  the least to keep running matters more than what is fastest to write.
- **The project is open source and meant to be reproduced.** Anyone should be
  able to run it locally and to host their own instance.

## Accepted

### 1. The archive is the source of truth

- **Decision.** Every file OFCOM publishes is kept in a separate repository,
  [swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data), both
  as the original and as one site per line. The database is derived from it.
- **Why.** OFCOM replaces its file every day and keeps no history. A day that
  is not archived is lost for good. With the archive, a bug in the parser or a
  lost database costs time, never information.
- **Rejected.** Keeping history only in the database: a parsing error would
  then be permanent. Keeping the archive in this repository: every clone would
  download years of data.
- **Revisit when.** The archive outgrows what a git repository handles well.

### 2. One public API, and every client goes through it

- **Decision.** The website, the MCP server and third parties read the same
  public HTTP API. Nothing else reaches the data.
- **Why.** Reading the data without opening the map is a goal of the project,
  not a side effect. If the map needs something the API lacks, third parties
  lack it too, and the gap is visible at once.
- **Rejected.** Letting the website query the database directly: quicker to
  build, but the API would then lag behind the map.
- **Revisit when.** Nothing foreseeable.

### 3. Go for the backend

- **Decision.** The API, the daily import and the MCP server are written in Go.
- **Why.** The backend is a long-lived public service run on Kubernetes by one
  person. Go gives a single static binary, few dependencies to follow, and a
  language that promises not to break existing code. The parts that must last
  the longest get the most stable language.
- **Rejected.** TypeScript everywhere: one language for every contributor and
  the fastest route to a first version, but a faster-moving ecosystem to keep
  up with. Python: the best tools for geodata and analysis, which nothing needs
  before coverage modelling, and a heavier runtime.
- **Cost.** The parser, first written in TypeScript, was ported to Go in
  roadmap step 1. The repository has two toolchains.
- **Revisit when.** The priority becomes contributor reach over upkeep, or the
  backend turns out to need analysis libraries that only Python has.

### 4. TypeScript for the website

- **Decision.** The website and the map are written in TypeScript, with Astro
  for the pages and React with MapLibre GL for the map.
- **Why.** The map runs in the browser, so the language is not a choice. The
  site is mostly pages of content in four languages around one very
  interactive map, which is what Astro is built for: little JavaScript sent,
  routing by language included, the map as one isolated component.
- **Rejected.** Next.js: the most widespread, but heavier and harder to host
  oneself. SvelteKit: light and fast, with fewer contributors than React.
  TanStack Start: well typed, and younger than the others.
- **Revisit when.** The whole site becomes one application rather than pages
  around a map. The framework can change without touching the backend.

### 5. Python later, and apart

- **Decision.** No Python until something needs it. Coverage modelling, the
  likely first need, will be a separate job that reads the database and writes
  its results back.
- **Why.** Three languages for one maintainer is one too many, and nothing in
  versions 0.1 or 1.0 calls for Python. A separate job can be added without
  touching the API.
- **Rejected.** A Python backend from the start, see decision 3.
- **Revisit when.** Analysis becomes the core of the project before 1.0.

### 6. PostgreSQL with PostGIS

- **Decision.** One PostgreSQL database with the PostGIS extension.
- **Why.** The questions are spatial ("what is around here", "in this
  municipality") and temporal ("what changed, and when"). PostGIS also does the
  rigorous transformation from the Swiss grid to WGS84, which approximate
  formulas miss by up to three metres near Geneva.
- **Rejected.** Static files: no real API. SQLite or DuckDB: awkward with
  several replicas of the API, and no path to the writes that speed tests will
  need.
- **Revisit when.** Nothing foreseeable.

### 7. SQL written by hand, typed code generated from it

- **Decision.** Queries are written in SQL. A generator turns them into typed
  Go code. No object-relational mapper.
- **Why.** PostGIS is driven in SQL. A layer that hides SQL gets in the way as
  soon as a query becomes spatial, and hand-written queries are easy to review.
- **Rejected.** An object-relational mapper.
- **Confirmed in roadmap step 2.** The driver is `pgx` and the generator is
  `sqlc`. `sqlc` reads the schema from the migrations and needs no database
  to run. It is not a dependency of the program: `go generate` runs a pinned
  version of it, and the code it writes is committed.
- **Revisit when.** Nothing foreseeable.

### 8. A generated API contract, committed to the repository

- **Decision.** The backend prints the API contract from its code
  (`swisscoverage openapi`). The result is committed as `openapi.json`, and CI
  fails when the committed file differs from what the code prints.
- **Why.** The contract is the only thing the website and the MCP server know
  about the backend. Committed, every change to it appears in a pull request's
  diff. The website's types and the MCP server's client are generated from it,
  so a breaking change fails a build instead of production.
- **Rejected.** Writing the contract by hand first: more rigorous, slower for
  one maintainer. GraphQL: more than read-only data needs.
- **Revisit when.** Third parties depend on the API enough to want each change
  reviewed before any code is written.

### 9. The MCP server is a separate client of the API

- **Decision.** The MCP server is its own package and its own deployment. It
  calls the public API over HTTP, through a client generated from
  `openapi.json`, and has no access to the database. Assistants reach it over
  Streamable HTTP. It is written in Go, as the `mcp` command of the backend
  program.
- **Why.** It proves the API is enough: what the MCP server cannot do, no third
  party can. There is one path to the data to secure, not two. And it can be
  replaced without touching anything else.
- **Rejected.** Mounting the MCP tools inside the API on the same queries: one
  service fewer, but a second path to the data to secure and to keep
  consistent.
- **Cost.** One more deployment, from the same image, and one more HTTP round
  trip per question.
- **Guardrail.** Sharing a program with the API must not become sharing its
  access. A test fails the build when the MCP package imports the API package,
  the store or a database driver, and the deployment gives it no database
  credentials.
- **Revisit when.** The Go SDK for MCP proves limiting. Because the server is
  only a client of the API, it can then be rewritten in another language
  without affecting the rest.

### 10. One backend program with several commands

- **Decision.** The Go backend is one program. `serve`, `mcp`, `ingest` and
  `migrate` run in production; `parse` and `openapi` are tools for developers.
  It ships as one image. The website ships as a second image.
- **Why.** One build from one commit for the API, the MCP server and the
  import, instead of three to publish and to keep in step.
- **To know.** Built together does not mean running the same version at every
  moment: two versions overlap during an update and after a rollback. The
  schema and the API therefore stay compatible with the previous version, and
  the API is updated before its clients and rolled back after them.
- **Rejected.** One image per service: finer builds, more to publish.
- **Revisit when.** The image becomes heavy, or one command needs dependencies
  the others should not carry.

### 11. A site is its label and its position

- **Decision.** A site is identified by the pair of its station label and its
  position.
- **Why.** OFCOM publishes no stable identifier. The label alone is not
  unique: one label appears at up to 14 positions. The pair was unique in the
  snapshot of 23 November 2026.
- **Limit.** A site moved by a few metres appears as a removal followed by an
  addition.
- **Revisit when.** A few weeks of archive show how often that happens. Sites
  that moved could then be matched afterwards.

### 12. One payload of stations first, vector tiles later

- **Decision.** Version 0.1 serves all stations to the map in one cached
  response. Vector tiles come with version 1.0.
- **Why.** 23,000 points fit in one response. Filters are then instant, and
  MapLibre clusters the points itself.
- **Rejected for now.** Vector tiles produced by PostGIS: needed once the map
  shows cells and antenna beams, more than version 0.1 requires.
- **Confirmed in roadmap step 3.** The response is a GeoJSON
  FeatureCollection, which MapLibre loads and clusters as it is, with what the
  map filters on and nothing more; the rest is in each station's own
  response. On the snapshot of 24 November 2026, 22,761 sites, it is 5.6 MB,
  and 670 KB with gzip.
- **Revisit when.** The response proves too heavy on a phone.

### 13. The database runs inside the cluster

- **Decision.** PostgreSQL runs in the Kubernetes cluster, managed by the
  CloudNativePG operator, with backups to object storage.
- **Why.** The same Helm chart then works on any cluster, which decision 14
  requires. In November 2026 the intended host listed managed PostgreSQL as
  coming soon, with no information on PostGIS. And since the database can be
  rebuilt from the archive, the risk is low.
- **Rejected.** A managed database: not available. A database on a separate
  machine: a second system to maintain.
- **Revisit when.** A managed PostgreSQL with PostGIS becomes available, or the
  database starts to hold data that cannot be rebuilt.

### 14. Kubernetes with a Helm chart

- **Decision.** Production runs on Kubernetes, described by a Helm chart. The
  public instance is meant for a managed cluster in Switzerland, and the chart
  must also work on a self-managed cluster. Docker Compose is for local work
  and tests only.
- **Why.** Updates without downtime, and a standard deployment that others can
  reproduce.
- **Cost.** More expensive and more moving parts than one server. Given the
  size of the data, load is not what justifies it.
- **Rejected.** One server with Docker Compose: cheaper and simpler, with
  downtime at each update and nothing others can reuse as is.
- **Revisit when.** The cost outweighs the benefit for a project of this size.

### 15. Deployment by GitHub Actions, after approval

- **Decision.** A merge to `main` builds and publishes the images. Deploying
  them runs through a protected GitHub environment and waits for the
  maintainer's approval. The maintainer starts the workflow Deploy for a
  commit of `main`, whose images it deploys by their digest; a commit
  older than the one running is a rollback (amended 30 November 2026).
- **Why.** Simple, traceable, and nothing reaches production unattended.
- **Rejected.** A GitOps controller in the cluster (Argo CD, Flux): useful with
  several people or environments, too much for one maintainer.
- **Revisit when.** Other people deploy, or there are several environments.

### 16. Cloudflare in front of the public hostnames

- **Decision.** The domain's name servers point to Cloudflare, which sits in
  front of every public hostname: the website, the API and the MCP server.
- **Why.** Public data that changes once a day suits a CDN well. The cluster
  receives less traffic and is not exposed directly.
- **To know.** All visitor traffic then passes through a company outside
  Switzerland, which weakens a "hosted in Switzerland" claim. The data itself
  is public.
- **Guardrail.** Nothing may depend on it. The website and the API send
  standard cache headers and work without it, and the Helm chart does not
  assume it.
- **Revisit when.** It gets in the way of API or MCP clients, or the project
  wants to state that no traffic leaves Switzerland. How it connects to the
  cluster and what it caches are decision 32.

### 17. AGPL-3.0 for the code

- **Decision.** The code is licensed under AGPL-3.0-only. The data keeps the
  terms of its source.
- **Why.** Anyone who runs a modified version as a network service must offer
  its source, so improvements stay open.
- **Rejected.** A permissive licence, which allows closed forks. A
  non-commercial licence, which is not open source. AGPL does not forbid
  commercial use.
- **Revisit when.** Nothing foreseeable.

### 18. A site's history is a list of periods between snapshots

- **Decision.** A snapshot is identified by its publication time. For each
  site the database keeps one row per period during which its published
  values stayed the same, bounded by the publication times of the snapshot
  that first showed them and of the first snapshot that no longer did. Whether
  a site is published today follows from its periods: it is when one of them
  has no end.
- **Why.** The file changes little from one day to the next: a few hundred
  sites out of 23,000. One row per site and per day would be 8 million rows a
  year that say nothing new. With periods, what was published at any moment is
  one comparison of dates, and what changed between two moments is one query.
- **Rejected.** One row per site and per snapshot. Numbering the snapshots
  and referring to the numbers: every question about a date would need the
  snapshot table. A "last seen" column on the site: one write per site and per
  day for something the periods already say.
- **Revisit when.** The detailed data of version 1.0 arrives: antennas and
  cells will need the same treatment, and may show its limits.
- **Accepted.** 25 November 2026.

### 19. The import only moves forward, and trusts nothing

- **Decision.** The import loads snapshots in the order they were published.
  What is loaded must be the beginning of the archive's index, snapshot for
  snapshot. The import therefore refuses a snapshot older than one that is
  loaded, an index that no longer lists a loaded snapshot, and a loaded
  snapshot whose checksum changed. It also refuses a file that is not the one
  the index describes, a snapshot dated more than a day in the future, and a
  file with less than half the sites published before it, unless a person
  allows that one file.
- **Why.** Each snapshot is recorded as differences from the one before, so
  inserting one in the middle would mean rewriting what follows. And the
  archive is written by an unattended job: a wrong or truncated file would
  otherwise end thousands of sites in a history that is meant to be kept.
- **Consequence.** To take in a snapshot found later, or to apply a parser fix
  to the past, load the archive into an empty database. That takes seconds
  per snapshot, and decision 1 is what makes it possible.
- **Rejected.** Rewriting periods in place when an older snapshot arrives:
  far more code, for a case the archive is built to avoid.
- **Revisit when.** Rebuilding takes too long to be the answer.
- **Accepted.** 25 November 2026.

### 20. Migrations are plain SQL files applied by the program

- **Decision.** The schema is a numbered list of SQL files, embedded in the
  program and applied by `swisscoverage migrate`, each in its own transaction.
  There is no way back: a change is a new file, and a merged file is never
  edited. The runner is about a hundred lines of our own.
- **Why.** The files are the single description of the schema: `sqlc` checks
  the queries against them. Rolling back is done by running the previous
  version of the program, which the schema must keep working with
  (decision 10), not by undoing a migration.
- **Rejected.** A migration library (golang-migrate, goose, tern): a
  dependency to follow for something this small, most of it for the way back
  we do not use.
- **Revisit when.** A migration must run outside a transaction, such as
  building an index without blocking writes on a large table.
- **Accepted.** 25 November 2026.

### 21. Huma describes the API

- **Decision.** The API is written with [Huma](https://huma.rocks), on the
  standard library's router. Its routes and the Go types of their parameters
  and responses are what Huma turns into the OpenAPI 3.1 contract
  (decision 8), and what it validates each request against.
- **Why.** One description gives the contract, the validation and the
  documentation of each field, so they cannot disagree. Its adapter for the
  standard library's router compiles only Huma's own packages: the formats,
  routers and command-line helpers it can use are left out. Adding it raised
  the versions of `golang.org/x/text` and `golang.org/x/sync`, which `pgx`
  uses, because Huma asks for newer ones.
- **Rejected.** Writing the contract by hand and checking the handlers
  against it: decision 8 already rejected writing it first, and a generator of
  our own would be more code than the API. Generators that start from the
  contract (`ogen`, `oapi-codegen`): the same objection. Annotations in
  comments (`swaggo`): OpenAPI 2 only, and nothing checks them against the
  code.
- **To know.** Huma marks lists as nullable by default; the API turns that
  off, since every list it returns is a list, empty when there is nothing.
  Its pages of documentation, which load scripts from a CDN, and the
  `$schema` member it adds to responses are turned off too. The API serves
  the contract itself, as `openapi.json` holds it, rather than through Huma's
  routes, which also serve YAML and OpenAPI 3.0 variants.
- **Revisit when.** Huma stops being maintained, or a version breaks the
  contract it generates.
- **Accepted.** 25 November 2026.

### 22. A station's identifier is its position and its label

- **Decision.** The API identifies a site by `east_north_label`: its LV95
  position as published, in metres, and its label, such as
  `2683328_1247916_Sunrise ZH601-1`. That is the identity of decision 11,
  written as one string.
- **Why.** OFCOM publishes no identifier. The database numbers its rows, but
  those numbers change when the archive is loaded again into an empty
  database, which is how a parser fix reaches the past (decision 19). The
  position and the label do not change, so a link to a station keeps working.
  The identifier also reads back into the site without a table to look it up
  in.
- **Rejected.** The database's numbers: they change on a rebuild. A hash of
  the label and the position: as stable, but opaque, and it needs a column
  to search by.
- **Limit.** The identifier is as long as the label, and holds what the label
  holds, line breaks included: a client percent-encodes it in a path. The API
  reads one of up to 1000 characters, which leaves 100 for the position to a
  label of 900. A longer label is kept as published, and the parser warns
  that its site may not be read by its identifier. A site moved by a few
  metres gets a new identifier, as it becomes a new site (decision 11).
- **Revisit when.** OFCOM publishes identifiers, or decision 11 changes.
- **Accepted.** 25 November 2026.

### 23. Responses are cached by what they contain

- **Decision.** Every successful response carries an ETag computed from its
  body and may be reused for five minutes. A request that sends that ETag
  back gets 304 Not Modified. Errors are never cached. Every list is
  paginated, at most 1,000 items at a time, except the list of every station.
- **Why.** The data changes once a day, so nearly every request can be
  answered by a cache: the browser's, Cloudflare's or any other
  (decision 16). An ETag taken from the body changes exactly when the
  response does, after an import or after a new version of the program writes
  it differently, with no version number to remember to change. Five minutes
  is short enough for a new snapshot to show quickly and long enough to spare
  the database.
- **Cost.** The API builds a response before it can tell that it did not
  change: a 304 saves the transfer, not the work. Behind a cache that is
  rarely felt; without one, the list of every station costs about half a
  second of the database's time per request.
- **Rejected.** An ETag from the latest snapshot alone: cheaper, but wrong
  for a day after a deployment that changes a response.
- **Revisit when.** The work behind each request becomes the bottleneck. The
  API can then keep the latest response in memory.
- **Accepted.** 25 November 2026.

### 24. Pages rendered on a server, and a page per station

- **Decision.** The website's pages are rendered on a server: Astro in server
  mode, with the standalone server of `@astrojs/node`, run by Bun. Each
  station has its own address, `/{language}/stations/{id}`, a complete page
  with its history. On the map it opens as a sheet over the map, which links
  to that page; the map's own address names the open station in its query,
  `?station=`, with the filters and the position. Every page lives under its language, `/fr/`, `/de/`, `/it/` and
  `/en/`; the root sends each visitor to the language their browser ranks
  highest, or to English.
- **Why.** A station's address can be shared and found by search engines,
  and a page with its content in the HTML works before the map's JavaScript
  has loaded. The server calls the API like any other client (decision 2),
  from an address set by its operator.
- **Cost.** The `web` image runs a server exposed to the internet instead of
  serving files, and is a part of the threat model. Bun runs it although
  `@astrojs/node` targets Node: one runtime for the whole TypeScript side, at
  the risk of a difference that Astro's own tests would not catch.
- **Rejected.** A map only, served as static files: simpler to host, but a
  station could only be shared as an address that search engines do not
  read, and its page would show nothing until the map had loaded. Node to
  run the server: the reference runtime for the adapter, and a second
  toolchain beside Bun.
- **Revisit when.** Bun breaks the server in a way that Node does not, or the
  site no longer needs a page per station.
- **Accepted.** 26 November 2026.

### 25. OpenFreeMap's Liberty style for the base map

- **Decision.** The map is drawn on OpenFreeMap's public instance, with its
  Liberty style, loaded by each visitor's browser from
  `tiles.openfreemap.org`. Place names are shown in the visitor's language
  where OpenStreetMap has one, otherwise in the local one. The source, its
  terms and its attribution are in [data-sources.md](data-sources.md).
- **Why.** Chosen by the maintainer on a comparison of six base maps around
  Biel and the Jura, with real stations on top: four OpenFreeMap styles and
  two swisstopo ones. Liberty reads best under 23,000 coloured points. It
  needs no key and no account, has no limit on map views, and is built from
  OpenStreetMap, so it also covers the stations across the border.
- **Cost.** The site depends on a free service run by one company, with no
  guarantee of service. Visitors' browsers contact it, through Cloudflare.
- **Rejected.** swisstopo's base maps: official and the most precise inside
  Switzerland, but not preferred on the comparison. The other OpenFreeMap
  styles: Positron, lighter, Bright, more contrasted, and Dark.
- **Revisit when.** The public instance becomes unreliable, changes its terms,
  or stops: the same style can then be served from a self-hosted
  OpenFreeMap, or swisstopo's base map can replace it.
- **Accepted.** 26 November 2026.

### 26. Tailwind CSS for the website's styles

- **Decision.** The website is styled with Tailwind CSS 4, through its Vite
  plugin: classes in the markup of the Astro pages and the React components.
  The site's colours (`background`, `foreground`, `muted`, `border`,
  `accent`, `danger`) are CSS variables, with a light and a dark value,
  exposed as Tailwind colours in `web/src/styles/global.css`, which also holds
  the default look of links, the browser's tap feedback that Tailwind's reset
  removes, and two variants: `phone:` up to 640px wide, and `hover:` as plain
  CSS has it. The only other plain CSS styles MapLibre's own controls, which
  classes in our markup cannot reach (`web/src/map/map.css`).
- **Why.** The map is about to grow a panel of filters, then a search and
  more pages. One scale of spacing, sizes and colours, used from the markup,
  keeps them consistent, and the styles of a component live and go with it.
  The CSS written by hand until then was small enough to move over without a
  visible change.
- **Cost.** One more build dependency. The markup carries long class lists.
  Tailwind 4 needs recent browsers: Safari 16.4, Chrome 111 and Firefox 128,
  or later.
  Tailwind's styles live in CSS layers, so a stylesheet outside them, such as
  MapLibre's, wins over a class: the map's container needs `absolute!`.
- **Rejected.** Plain CSS with a convention: workable at this size, but each
  new component would choose its own sizes again. CSS modules: scoped, with
  the same cost.
- **Revisit when.** The site moves to another framework, or Tailwind's next
  major version changes how it is configured.
- **Accepted.** 26 November 2026.

### 27. swisstopo's location search, called from the browser, finds addresses

- **Decision.** The map's search finds addresses, postcodes and
  municipalities with the location search of the geo.admin.ch API, which each
  visitor's browser calls itself, from the same field as the search by
  label. It asks only for the origins `address`, `zipcode` and `gg25`, once
  three characters are typed and the visitor has paused for 300 ms, and keeps
  five places. When a station label matches and the service only guessed, the
  places are not shown. The source, its terms and its attribution are in
  [data-sources.md](data-sources.md).
- **Why.** It is the federal register of building addresses, free, without a
  key, open to calls from any origin, and its terms count a web application's
  visitors as fair use. Called from the browser, each visitor's requests count
  against their own address, and the site runs no relay. One field is
  simpler for visitors than two.
- **Cost.** What a visitor types goes to the Confederation's servers, along
  with their IP address, station labels included once they reach three
  characters. The search depends on a service with no guarantee, and
  `api3.geo.admin.ch` joins the origins that a Content Security Policy,
  which the website does not send yet, must allow.
- **Rejected.** A relay on the site's server: it would hide the visitor's
  address from swisstopo, but send every visitor's searches from one
  address, where the terms' 40 requests a minute would likely count them all
  together, and add a service to run. Nominatim, on OpenStreetMap: the usage
  policy of its public instance forbids search as you type. Two separate
  fields: a second place to type, for no gain.
- **Revisit when.** The service changes its terms or its limits, or the site
  needs more than 20,000 visitors a day to search: swisstopo asks to be
  contacted first.
- **Accepted.** 28 November 2026.

### 28. The API's documentation is generated from its contract

- **Decision.** The page `/{lang}/api` of the website is made from
  `openapi.json`, which the website is built with: its endpoints, parameters,
  limits, responses, errors, caching headers and types, with their
  descriptions in the English of the contract. Only the frame is translated
  into the four languages: the titles, the labels, the introduction and
  OFCOM's attribution. The examples are `curl` commands built from the
  examples that the contract gives for its parameters, at the origin of
  `SWISSCOVERAGE_API_URL`. A parameter without an example is left out of the
  command, so an example in the contract must make a request that works.
  There is no interactive reference: the page links to the contract, which
  the API serves at `/v1/openapi.json`.
- **Why.** The page cannot disagree with the API: a change to the contract
  changes the page, and a test fails when the page leaves out an operation,
  a parameter or a type. The descriptions are written once, next to the code
  (decision 21), instead of four more times by hand. The examples use the
  origin the map already calls, so they run as they are, locally and once
  online.
- **Cost.** The reference is in English on the French, German and Italian
  pages. The page shows no example responses, since the contract gives none.
- **Rejected.** A page written by hand in four languages: four texts to keep
  in step with the contract, which no test could check. An interactive
  reference such as Scalar, Redoc or Swagger UI: a large dependency in the
  website, in English only, that adds requests from the browser and would
  have to be described on the page about the site; anyone can load the
  contract into such a tool themselves.
- **Revisit when.** Readers ask for the reference in their language, or for
  trying requests from the page.
- **Accepted.** 28 November 2026.

### 29. The website on swisscoverage.ch, the API on api.swisscoverage.ch

- **Decision.** The website answers on `swisscoverage.ch`, and
  `www.swisscoverage.ch` redirects to it. The API answers on
  `api.swisscoverage.ch`, at the paths of its contract, under `/v1`.
  `mcp.swisscoverage.ch` is kept for the MCP server.
- **Why.** The API's address then depends on nothing the website does: its
  routes, its redirects or its rewrites. Each hostname can be cached,
  limited and moved on its own. Clients get one origin for the API that will
  not change.
- **Rejected.** The API under `swisscoverage.ch/api`: one hostname and no
  cross-origin request from the map, but the API would share the website's
  origin and its routing, and keeping their caches, limits and moves apart
  would rest on rules by path.
- **Revisit when.** A reason appears to serve the API from the website's
  origin, such as a browser rule that cross-origin requests break.
- **Accepted.** 29 November 2026.

### 30. Infomaniak's Kubernetes service, two small nodes, a shared control plane

- **Decision.** The public instance runs on Infomaniak's Kubernetes Service,
  in Switzerland, with the shared control plane, which is free, and one pool
  of two nodes of 2 vCPU and 4 GB, such as `a2_ram4_disk20_perf1` in the
  price list; the flavours the service offers are confirmed when the
  cluster is created. A load balancer of Infomaniak's gives the cluster its
  public address.
- **Why.** Two nodes, so that a node can be drained for an update while the
  other serves the website and the API, which run twice each (see
  [architecture.md](architecture.md)). By estimate, two nodes of 4 GB hold
  everything the cluster runs, the database's two instances included
  (decision 31). Measured on the cluster, on 29 November 2026: each node
  of 4 GB leaves 2.4 GiB to the pods, and those of the project use about
  1 GiB on each, the archive loaded. They fit once the database and the
  Gateway's proxies request what they use (`deploy/cluster`), and a drain
  of a node, tried on purpose, left the other holding the primary, the
  API, the website and the proxies. During
  an outage of the shared control plane, what runs keeps running; what
  needs the Kubernetes API waits: deployments, a database failover after a
  crash, the renewal of a certificate, and moving pods off a failed node.
  The project can afford that wait.
- **Cost.** About CHF 27 a month before VAT, from Infomaniak's price list of
  29 November 2026, for a month of 730 hours: two nodes at CHF 0.01043 an
  hour (CHF 15.23), the load balancer at CHF 0.0137 an hour (CHF 10.00), two
  volumes of 10 GB at CHF 0.00012 per GB and hour (CHF 1.75), and the
  backups in object storage, CHF 0.000015 per GB and hour (a few cents).
  The load balancer's public IPv4 address may add up to CHF 3.34, the price
  of a reserved one. The control plane has no SLA.
- **Rejected.** One node, with one database instance: about CHF 8.50 a month
  less, but each update of the node, which Infomaniak may impose, interrupts
  the website and the API. A
  dedicated control plane (Dedicated 4, from CHF 0.04 an hour, about CHF 29
  a month), with a 99.9 % SLA and a highly available etcd: it would double
  the bill for an outage the running site does not feel.
- **Revisit when.** The load needs more, such as when the MCP server joins:
  nodes of 8 GB, or a third node of 4 GB, are the next step. Or a control
  plane outage gets in the way of a deployment that matters, or the prices
  change.
- **Accepted.** 29 November 2026.

### 31. Two database instances, backed up to object storage in Switzerland

- **Decision.** CloudNativePG runs PostgreSQL as two instances, a primary
  and a replica, on the two nodes. It backs the database up to Infomaniak's
  object storage, S3-compatible and in Switzerland, through its Barman Cloud
  plugin: a base backup every day and the write-ahead log continuously, kept
  14 days.
- **Why.** Before a node is drained, CloudNativePG switches the primary to
  the other instance: the API loses its connections for about half a
  minute, measured by draining a node on 29 November 2026, instead of
  stopping until the database has moved. With one instance,
  CloudNativePG's disruption budget blocks the drain until someone declares
  the maintenance by hand, or the provider forces it, and the API stops while
  the database moves: a minute or two by estimate, after a wait that has no
  bound.
  The backups cost almost nothing and spare reloading the whole archive,
  which takes longer as it grows ([architecture.md](architecture.md)).
- **Cost.** A second volume and the memory of a second PostgreSQL. The
  backups stay with the same provider as the cluster: the archive in
  `swisscoverage-data` remains the copy kept elsewhere.
- **Rejected.** One instance: cheaper, with a longer interruption of the API
  at each update of the cluster. Backups to another provider: a second account
  and second credentials, for data that can be rebuilt anyway.
- **Revisit when.** The database holds data that cannot be rebuilt, such as
  speed tests: the backups then need a copy outside Infomaniak.
- **Accepted.** 29 November 2026.

### 32. Cloudflare as a plain proxy, caching static files at first

- **Decision.** Cloudflare serves the domain's DNS, and proxies each public
  hostname to the cluster's load balancer, without a tunnel. At first it
  caches what it caches by default on the free plan: it decides by the
  extension at the end of the address, so it keeps the static files, such
  as scripts, styles and fonts, and not the pages nor the API's responses,
  which have none. A rare station whose label ends like a file name is the
  exception: its response from the API may be kept the 5 minutes it allows
  (decision 23). Its page is not: the website sends `Cache-Control:
  no-cache` on its pages and `no-store` on its errors, which Cloudflare
  follows, and its browser setting respects the origin's headers. One rate
  limiting rule, the only one of the free plan, limits each address on the
  paths under `/v1/` to 30 requests in 10 seconds.
- **Why.** A plain proxy leaves the site reachable without Cloudflare: the
  DNS then points at the load balancer, and a restriction of the origin to
  Cloudflare, if there is one, is lifted (decision 36). This
  is what decision 16's guardrail requires. Caching the API at the edge is
  decided with measurements, once the site is online: the API already sends
  the headers that allow it (decision 23), so it is a Cache Rule to add, not
  a change to the code. The rate limiting rule is what the threat model asks
  of step 6 against a client that asks in a loop.
- **To know.** On the free plan, a rate limiting rule matches only on the
  path and on whether a bot is verified, not on the hostname, counts per
  address over 10 seconds and blocks for 10 seconds. Its threshold came
  from the requests a visitor of the map makes, measured on 30 November
  2026: one to load every station, then one per station opened; the pages
  of stations are rendered by the website's server, which calls the API
  inside the cluster. It limits what comes through this domain: the origin
  accepts Cloudflare alone (decision 36), though another of Cloudflare's
  customers could point a domain at the origin's address, without this
  limit.
- **Rejected.** A tunnel (`cloudflared` in the cluster): it would save the
  load balancer, CHF 10 a month, and the public address, but the site would
  then answer only through Cloudflare. Caching the API's responses from the
  first day: it would spare the database, whose list of every station costs
  about half a second a request (decision 23), but it adds a cache to
  understand when something goes wrong, before any traffic shows it is
  needed. Meanwhile the rate limit and the browsers' own cache cover the
  API.
- **Revisit when.** Measurements show that the cluster would gain from the
  cache, or Cloudflare gets in the way of the API's clients.
- **Accepted.** 29 November 2026.

### 33. Let's Encrypt certificates at the origin, Cloudflare in Full (strict)

- **Decision.** The cluster holds a certificate from Let's Encrypt for each
  public hostname, which cert-manager obtains with HTTP-01 challenges and
  renews. Cloudflare connects to the origin in Full (strict) mode, which
  checks that certificate. The origin itself redirects HTTP to HTTPS, except
  for the challenges, and Cloudflare's "Always Use HTTPS" stays off.
- **Why.** A certificate that browsers trust keeps the origin usable without
  Cloudflare, once any restriction to Cloudflare is lifted. HTTP-01 needs no
  credentials outside the cluster and works with any DNS provider. Cloudflare's own redirect would send the challenges to
  HTTPS before the origin has a certificate; its documentation says nothing
  of these challenges, so the origin handles the redirect, as it would
  without Cloudflare.
- **Rejected.** A certificate from Cloudflare's Origin CA: valid fifteen
  years and simple, but trusted by Cloudflare alone, so the origin could not
  serve browsers directly. DNS-01 challenges: they would put a Cloudflare API
  token in the cluster and tie each renewal to Cloudflare's API. Full mode
  without strict: Cloudflare would accept any certificate from the origin.
- **Revisit when.** HTTP-01 challenges fail behind the proxy in practice, or
  a wildcard certificate becomes useful.
- **Accepted.** 29 November 2026.

### 34. Gateway API, served by Envoy Gateway

- **Decision.** The Helm chart routes the public hostnames with the Gateway
  API (`Gateway`, `HTTPRoute`), not with `Ingress`. The class of its
  `Gateway` is a setting. It uses the Gateway API's own features only, no
  controller's extension, among them the redirect from HTTP to HTTPS, whose
  `scheme` field is an extended feature: one that a controller may leave
  out, so the chosen controller must support it. The public cluster serves
  it with Envoy Gateway, behind the load balancer, which supports them.
- **Why.** Infomaniak's cluster comes without any ingress controller. The
  most used one, ingress-nginx, has had no release and no security fix since
  March 2026. Kubernetes recommends the Gateway API in its place, and no
  longer adds features to `Ingress`; several controllers implement it. The
  chart's routes then work with any of them that supports the features it
  uses, on a managed or a self-managed cluster (decision 14). Envoy Gateway is a CNCF
  project that implements the Gateway API and nothing else, releases often,
  and works with cert-manager for the challenges and the certificates.
- **Rejected.** ingress-nginx: no longer maintained. Traefik or another
  controller through `Ingress`: they work, but `Ingress` is the API that
  Kubernetes no longer develops, and each controller extends it with its own
  annotations.
- **Revisit when.** Envoy Gateway stops being maintained, or the cluster
  offers a Gateway API implementation of its own.
- **Accepted.** 29 November 2026.

### 35. The database and the programs, two Helm releases

- **Decision.** The cluster runs two releases in the application's namespace:
  `database`, from `deploy/charts/database`, which holds the CloudNativePG
  cluster, its roles and its backups, and `swisscoverage`, from
  `deploy/charts/swisscoverage`, which holds the programs. The migrations
  are a Helm hook of the second, run before each installation and upgrade.
  The passwords of the import's and the API's roles, and the object store's
  key, are secrets created in the cluster, which the charts name and do not
  create.
- **Why.** A rollback of the programs must not roll the database back: its
  image, its settings or its backups. With one release, `helm rollback`
  returns every resource of it to its previous state. The migrations need
  the database to exist before they run, and the programs need the
  migrations: within one release, the database would exist only once the
  hook that runs before it was done. Two releases put them in order: the
  database first, then the migrations, then the programs. Secrets that Helm
  generated would be written into its release records, readable wherever
  the release is, and would go through the machine that runs Helm, GitHub's
  in the deployment.
- **Rejected.** One chart with the database and the programs: one command
  to install, but a rollback that touches the database, and migrations that
  cannot run before the programs at the first installation. Passwords
  generated by the chart with Helm's `lookup`: no secret to create by hand,
  but each password in Helm's release records, and the deployment's access
  must read them.
- **Revisit when.** Helm can order the resources of one release, or roll
  back part of it.
- **Accepted.** 29 November 2026.

### 36. The origin accepts only Cloudflare, through the load balancer's allowed sources

- **Decision.** Since Cloudflare proxies the public hostnames (30 November
  2026), Infomaniak's load balancer accepts connections from Cloudflare's
  published address ranges only, which `deploy/cluster/public.yaml` lists
  as the allowed sources of the Gateway's Service
  (`loadBalancerSourceRanges`). Serving
  without Cloudflare starts with removing that list and applying the file
  again, which needs nothing from Cloudflare.
- **Why.** Tried on the cluster on 29 November 2026: with a range that
  leaves this machine out, the load balancer stopped answering it within
  20 seconds; with its address alone, it answered again; without the list,
  every address. The filter then stands in front of the cluster, at no
  cost. The other two ways the Open table listed fall away: the load
  balancer does not pass on the client's address (Envoy sees the load
  balancer's own), so a filter in the cluster could not tell Cloudflare
  apart; and Cloudflare's authenticated origin pulls would tie serving to
  a client certificate of Cloudflare's. Restricted, the origin also closes
  the gap of decision 32: no client goes around the rate limit by calling
  the load balancer directly.
- **Cost.** Cloudflare's ranges change rarely, and the list must follow
  them: an address it adds is refused until the list has it.
- **Rejected.** A filter in the cluster, on the client's address: that
  address does not reach the cluster. Authenticated origin pulls: a
  dependency on Cloudflare to serve at all, which decision 16 rules out.
- **Revisit when.** Cloudflare changes its ranges, or the project serves
  without Cloudflare.
- **Accepted.** 29 November 2026.

### 37. The cluster's Kubernetes API stays reachable from the internet

- **Decision.** The Kubernetes API of the public cluster answers any
  address, as Infomaniak sets it up, protected by its credentials: the
  maintainer's administrator kubeconfig, which stays on the maintainer's
  machine, and GitHub's access, which lives in the protected environment
  `production` and is used only by the workflow Deploy, once the
  maintainer has approved that run.
- **Why.** The workflow runs on GitHub's runners, whose addresses change
  from one run to the next, within thousands of ranges that GitHub
  publishes and changes every week: a list short enough for the cluster
  would refuse them. And what a stolen credential could do is bounded
  either way: GitHub's access upgrades the release `swisscoverage` and
  nothing else, through the admission policy of
  `deploy/cluster/github-policy.yaml`.
- **Cost.** A flaw in the Kubernetes API, or in the way it checks a
  token, is open to anyone, until Infomaniak updates the control plane.
  The token of GitHub's access does not expire: `deploy/cluster/README.md`
  says how to replace it.
- **Rejected.** A list with the maintainer's address alone: the workflow
  could no longer deploy, against decision 15. GitHub's published ranges:
  too many, and they change. A runner of GitHub's inside the cluster,
  which would let the list hold the maintainer's address alone: one more
  program to keep up, holding rights in the cluster. Runners with fixed
  addresses: a paid plan of GitHub's, for one deployment now and then.
  Tokens from GitHub's OIDC, which expire with the run: the cluster's API
  would have to trust GitHub's issuer, which a shared control plane does
  not let us set.
- **Revisit when.** The control plane can trust GitHub's OIDC tokens, the
  project runs a runner of its own, or the Kubernetes API has a flaw that
  a list of addresses would have stopped.
- **Accepted.** 30 November 2026.

### 38. The import is watched from outside, through the public API

- **Decision.** The workflow "Import is current" checks, after each run of
  the import, that the public API serves the newest snapshot that the
  archive held when that run started (`deploy/cluster/check-import.sh`).
  When it does not, the run fails, and GitHub e-mails the maintainer.
- **Why.** It checks what visitors get, so one check covers every way the
  import can fail to deliver: the job failing, never starting, refusing a
  snapshot that needs a person, or the API being down. It needs no access
  to the cluster, so it can run on a schedule without the approval that
  the deployment's access requires, and no service besides GitHub.
- **Cost.** It knows the import's hours from the chart's schedule. It
  learns of a failure 45 minutes after it, later when GitHub starts a
  scheduled run late, and never once GitHub turns the schedule off, as it
  does in a public repository without a commit for 60 days. A failure of
  the archive itself
  is the archive's workflow's to report.
- **Rejected.** Reading the CronJob's status through the Kubernetes API:
  a second access to the cluster, stored in GitHub outside the protected
  environment. A monitoring service that the import calls when it
  succeeds: a third party, and a change to the program and its network
  policy. An alert from inside the cluster: nothing there to send it yet.
- **Revisit when.** The cluster gets monitoring of its own, or the import
  runs at other times than its schedule.
- **Accepted.** 30 November 2026.

### 39. Releases prepared by release-please, one version for the repository

- **Decision.** The repository has one version, `vX.Y.Z`, for the program,
  the website, the images and the charts. release-please, run by the job
  `release` of CI on each commit of `main`, keeps a pull request open that
  prepares the next release: `CHANGELOG.md`, from the titles of the commits
  since the last release, and the version in both charts' `version` and in
  the `swisscoverage` chart's `appVersion`. Merging it is the release: the
  job `publish` tags that commit's images with the version beside the
  commit, then `release` tags the commit and publishes the release on
  GitHub with its changelog. Before 1.0, a `feat` makes a minor version, a
  `fix` a patch, and a breaking change a minor version too: 1.0 stays a
  choice, written in the commit as `Release-As: 1.0.0`. The first release
  is 0.1.0.
- **Why.** The titles of the squash-merged pull requests are already
  Conventional Commits, so nothing new is asked of a contributor, and no
  version is edited by hand. The release is a pull request: the maintainer
  sees the version and the changelog before deciding, as with every other
  change to `main`. It needs no secret: the workflow's own token, with the
  repository's setting that lets GitHub Actions open pull requests.
- **Cost.** GitHub waits for approval before it runs the checks of a pull
  request that this token opens or updates: the maintainer selects
  "Approve workflows to run" on the release pull request before merging
  it. Only the run of the release's own commit tags the release, after its
  images: when that run fails, the release waits until it is run again,
  and release-please opens no other release pull request meanwhile. The
  changelog is only as good as the titles. The version of `main` between
  two releases is the last one, and the deployment still names a commit,
  not a version. That setting also lets a workflow approve a pull
  request, which changes nothing while no approval is required. The
  release-please action holds `contents: write`, pinned to a commit like
  every action: it can create tags and releases, not push to `main`, which
  branch protection keeps to pull requests.
- **Rejected.** Changesets: a note in each pull request, and tools built for
  npm packages. semantic-release: a release for every merge, with no pull
  request to look at first, and versions it cannot write back to `main`. A
  GitHub App or a personal token, so that the release pull request starts
  its checks on its own: a secret to create, keep and renew, for a click
  per release. Versions that follow the roadmap's milestones, a patch for
  each `feat` until a milestone names the next minor version: a version
  number written by hand at each milestone.
- **Revisit when.** The website or the MCP server needs a release of its
  own, contributors other than the maintainer release, or the click per
  release becomes a burden.
- **Accepted.** 5 December 2026.

### 40. A cell is its code and its frequency, and every row is kept

- **Decision.** Within one workbook of the antenna database, a cell is the
  pair of its code (column C) and its transmission frequency (column H).
  The parser returns every row, in the sheet's order, with its row number,
  and decides nothing about rows that repeat a cell: `swisscoverage parse`
  counts them. A row is left out only when it has no position, or one far
  from Switzerland, with a warning, as a site is in the public file.
- **Why.** The code alone repeats: at Sunrise, 7,817 codes come in two or
  four rows, one per frequency. With the frequency, 81 pairs repeat at
  Swisscom and 106 at Sunrise in the delivery of 4 December 2026: 74 rows
  identical to another, and 113 pairs whose rows differ in one column: the
  canton (Q) for Sunrise's 32 and 12 of Swisscom's, the installation limit
  value (Y) for Swisscom's 69 others. Choosing one of those values would be inventing what OFCOM did not
  say; keeping the rows keeps it for step 14 to decide, with the history.
- **Cost.** A caller that wants one row per cell has to group them, and to
  choose between rows that differ.
- **Rejected.** The code alone, which merges a cell's frequencies. Dropping
  the identical rows in the parser: harmless today, but the parser would
  then say less than the file.
- **Revisit when.** A delivery gives a column that identifies a cell, such
  as the channel number (AB), or step 14 stores the cells.
- **Accepted.** 5 December 2026.

### 41. The antenna database archived without the names Excel records

- **Decision.** Each workbook of the antenna database goes into the archive
  as a copy that `scripts/delivery.sh`, in `swisscoverage-data`, writes:
  the names of who created and last saved it emptied (`docProps/core.xml`),
  and the folder it was saved in removed (`xl/workbook.xml`), every other
  part copied as it is. Each delivery has a release of its own, named after
  the day it arrived, and `ofcom/antenna-database/deliveries.ndjson` gives,
  for each file, its checksum, and the name and checksum of the file as
  OFCOM sent it. The guide, which names no one, is kept as sent.
- **Why.** The names are those of OFCOM's staff, and the folder names a
  user's home folder: neither is data about antennas, and the project
  publishes neither (step 11). The script checks that every other part has
  the size and CRC-32 it had, so the cells are the ones OFCOM sent, and
  whoever holds a workbook as sent can run it and compare. The checksum of
  the original ties each copy to what arrived.
- **Cost.** The archive's files are not byte for byte what OFCOM sent, and
  their own checksums depend on the `zip` that wrote the two new parts. A
  workbook with a part the script does not know, such as comments, is
  checked by hand first.
- **Rejected.** Keeping the originals as sent: they name people. Keeping
  them out of the archive, in a private place: the archive's point is that
  anyone can check the data. Exporting the cells to CSV: a file OFCOM never
  sent, with the dates and the text in another form.
- **Revisit when.** OFCOM sends another format, or a part with a name the
  script does not know.
- **Accepted.** 5 December 2026.

## Open

Not decided yet. Each has a recommendation and the step of the
[roadmap](roadmap.md) that settles it.

| Question                                     | Recommendation                                                                                                                                              | Settled in |
| -------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------- |
| Which source for cantons and municipalities? | swisstopo's open boundaries dataset, loaded into PostGIS, if its terms allow it. It is a new source: it goes into [data-sources.md](data-sources.md) first. | Step 9     |
