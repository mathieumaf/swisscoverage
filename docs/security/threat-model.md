# Threat model

What swisscoverage protects, from whom, and where. It is the context for
security review of pull requests, and the place that explains the promises in
[SECURITY.md](../../SECURITY.md).

Revisit this page when exposure, identity, data access or privileged
operations change: in practice, in the pull request that adds the database, the
API, the MCP server or the deployment, or that changes how the archive is
read.

## System and scope

swisscoverage turns official data about mobile network sites in Switzerland
into a map, a public API and an MCP server.

**What exists today**

- `backend/internal/ofcom`: a pure Go package that parses OFCOM's public
  GeoJSON file (`mobile_stations.go`) and the workbooks of its antenna
  database (`antenna_database.go`) into typed models. It has no network,
  file system, database or environment access, and uses the standard library
  only.
- `backend/cmd/swisscoverage`: the program. One command listens on the
  network, `serve`; the others are run by hand or by a job.
  - `parse` reads one file named by whoever runs it, or standard input, and
    prints what the parser makes of it. It writes no file and holds no
    credentials.
  - `migrate` changes the schema of the database named by `DATABASE_URL`.
  - `ingest` reads the archive over HTTPS and writes to that database.
  - `serve` answers HTTP requests with the public, read-only API, from that
    database, and the probes `/livez` and `/readyz`, outside the contract.
    It listens on `127.0.0.1:8080` unless told otherwise.
  - `openapi` prints the API's contract. It reads nothing.
- `backend/internal/archive`: the client that reads the archive's index and
  files. It treats both as untrusted.
- `backend/internal/store`: the schema, its migrations and the queries, for
  PostgreSQL with PostGIS. Queries are written in SQL with parameters and
  turned into Go code by a generator; none is built from strings.
- `backend/internal/api`: the routes of the API, built with Huma, which
  validates each request against the types the contract is generated from.
  It reads through the store only.
- `web/`: the website, in TypeScript with Astro. Its pages are rendered by a
  server, which Bun runs, and which calls the public API at the origin named
  by `SWISSCOVERAGE_SERVER_API_URL`, or by `SWISSCOVERAGE_API_URL` when that
  one is not set, `http://127.0.0.1:8080` by default. It holds no
  credentials and has no access to the database. Locally it listens on
  `127.0.0.1:4321`. Today it serves the map, on the home page of each
  language, a page per station, a page about the site and a page that
  documents the API, generated from the `openapi.json` it is built with. The map runs in
  the visitor's browser: it reads the stations
  from the public API origin, `SWISSCOVERAGE_API_URL`, the base map from OpenFreeMap
  (`tiles.openfreemap.org`), and the places a visitor searches for from
  swisstopo's location search (`api3.geo.admin.ch`).
- `deploy/compose.yaml`: a PostgreSQL with PostGIS for local work and tests,
  reachable from the machine it runs on only, with credentials written in the
  file. It holds nothing that cannot be loaded again from the archive.
- Continuous integration (`.github/workflows/ci.yml`): formatting, `go vet`,
  a check that the generated code is current, and tests for the backend
  against the database of `deploy/compose.yaml`; lint for the documentation
  and the TypeScript; for the website, a check that its types match the
  contract, type checks, tests and a build; for the images, a build, a run
  of the API and the website against an empty database, and a check that
  each stops on SIGTERM.
  It runs on every pull request and on `main`, with read-only permissions,
  except the `publish` and `release` jobs below.
- Two container images, `backend/Dockerfile` (the `swisscoverage` program
  alone, on a distroless static base) and `web/Dockerfile` (Bun and the built
  website, bundled with the packages it uses, on Bun's distroless base). No shell,
  an unprivileged user, base images pinned by digest, and a build context
  that `.dockerignore` limits to `backend/`, `web/` and `openapi.json`.
  On `main`, once every check has passed, the `publish` job pushes the images
  that CI built and ran to the GitHub container registry, tagged with the
  commit, and, for the commit of a release, with its version too. It is
  the only job with `packages: write`. It checks out that commit and its
  parent without credentials, only to read the version in
  `.release-please-manifest.json`, which must be `X.Y.Z`, then loads the
  images and pushes them.
- Releases: after `publish`, on `main`, the `release` job runs
  release-please (`release-please-config.json`), pinned to a commit, with
  `contents`, `issues` and `pull-requests: write` and the workflow's own
  token. It opens and updates the pull request of the next release, a
  changelog and the charts' versions. Only in the run of the commit that
  merges that pull request, once `publish` has tagged its images, does it
  tag the commit `vX.Y.Z` and publish the release on GitHub; every other
  run skips releases. The checks of that pull request run once the
  maintainer selects "Approve workflows to run".
  That token can open pull requests because of a repository setting
  ("Allow GitHub Actions to create and approve pull requests"), and cannot
  push to `main`, which branch protection keeps to pull requests. A release
  deploys nothing: the workflow Deploy names a commit.
- The Helm charts of `deploy/charts`: the database, run by CloudNativePG,
  and the migrations, a job of the backend image before each upgrade. The
  charts hold no password: they name secrets created in the cluster, which
  CloudNativePG reads. Each connection to the database goes over TLS, with
  `sslmode=verify-full` against the cluster's own authority, and the
  database refuses one without TLS. The migrations' container runs
  unprivileged, without the service account's token, on a read-only file
  system. The backups go to an object store with a key of their own.
  The API and the website run the same way, twice each. The public
  hostnames reach them through a Gateway, over HTTPS only, HTTP
  redirecting to it, and the API's hostname reaches `/v1` alone, not its
  probes. Network policies admit to the database the API, the import and
  the migrations only, admit to the API the Gateway and the website, and
  let the website reach the API and nothing else; the import reaches the
  database and HTTPS, for the archive.
  CI installs both charts, with the operators of `deploy/operators.sh`,
  each manifest checked against its checksum, in a throwaway cluster on the
  runner (`deploy/kind`), and checks these promises there.
- The public cluster, at Infomaniak (`deploy/cluster`), runs both releases
  behind its load balancer, which accepts Cloudflare's addresses alone and
  serves a certificate from Let's Encrypt. The workflow Deploy deploys to
  it, once the maintainer approves.
- Cloudflare in front of every public hostname, for DNS and as a proxy:
  it checks the origin's certificate in Full (strict) mode, keeps the
  static files, follows the `Cache-Control` of the website and the API, and
  limits the requests of each address to the API.
- The daily archive, in a separate repository,
  [`mathieumaf/swisscoverage-data`](https://github.com/mathieumaf/swisscoverage-data).
  A scheduled workflow there downloads OFCOM's file, commits it in a
  comparable form, lists it in an index of snapshots and attaches the original
  to a release
  (`scripts/archive.sh`, `.github/workflows/archive.yml`). Changes there do
  not go through this repository's pull requests or its CI.

**What is planned** ([architecture](../architecture.md)). Everything in this
list is an assumption until the code exists, and is marked _unverified_ below.

- The rest of the backend: `mcp`, the MCP server, as another command of the
  same program.
- The MCP server. Like the website, it is a client of the public API over
  HTTP and has no access to the database.

The public site answers on its hostnames, through Cloudflare. There are no
users, accounts or stored personal data.

## Assets

| Asset                         | Why it matters                                                                                                                                                                                                                                                                                                                       |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Integrity of published data   | The project republishes data under OFCOM's name. Wrong data misleads its users                                                                                                                                                                                                                                                       |
| The archive of daily files    | The history cannot be downloaded again; a lost or altered day is lost for good                                                                                                                                                                                                                                                       |
| The repository and its CI     | Whoever controls them controls what is built and published                                                                                                                                                                                                                                                                           |
| Release and deployment access | The `GITHUB_TOKEN` of `publish`, which writes the images, and of `release`, which writes tags, releases and the release pull request. The cluster's administrator kubeconfig, on the maintainer's machine only, and GitHub's access, limited to upgrading the programs in their namespace, in the protected environment `production` |
| Availability of the API       | _Unverified._ Others will build on it                                                                                                                                                                                                                                                                                                |

## Actors

- **Anonymous internet users.** Reach the public API and the map, and will
  reach the MCP server. Untrusted.
- **Contributors.** Open pull requests from forks. Their code and fixtures are
  untrusted until reviewed and merged.
- **The maintainer.** Merges, releases and deploys. Trusted.
- **Automation.** Dependabot and workflows acting with the repository's token.
  Trusted only within the permissions each workflow declares.
- **Upstream publishers.** OFCOM's servers and the package registry. Their
  content is trusted for what it claims to be, not for being safe to execute
  or well formed.

## Entry points and untrusted input

| Entry point               | State        | Input                                                                                                                                                                                                                                                                                                                                               | Handling                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| ------------------------- | ------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| OFCOM file                | exists       | A GeoJSON document of about 28 MB                                                                                                                                                                                                                                                                                                                   | `ParseMobileStations` validates the shape and the reference system, reads strings as data, and reports unknown labels as warnings                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| OFCOM workbooks           | exists       | A workbook of the antenna database, of up to about 30 MB, sent under the Freedom of Information Act and archived without the names of who saved it                                                                                                                                                                                                  | `ParseAntennaDatabase` checks the headers, refuses a workbook of several sheets or with dates counted from 1904, bounds each part, the rows, the shared strings and the warnings (boundary 1), reads strings as data, and reports unknown labels as warnings                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Samples in the repository | exists       | JSON and workbook samples added by contributors, under `testdata/`                                                                                                                                                                                                                                                                                  | Reviewed for provenance (`AGENTS.md`, Code Review Rules); parsed like any other file                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Pull requests from forks  | exists       | Code, workflows, lockfile                                                                                                                                                                                                                                                                                                                           | CI runs on `pull_request` with `contents: read` and no secrets; changes to workflows and dependencies are High risk                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Dependencies              | exists       | The Go toolchain, the `pgx` driver and Huma, and what they need, `sqlc` run by `go generate`, the database image, the base images of the two images (Go, distroless, Bun), GitHub actions, Biome, and the website's packages (Astro, its Node adapter, React, MapLibre GL, Tailwind CSS, `openapi-fetch` and their tools) from the package registry | CI installs the Go version that `backend/go.mod` names and refuses to download another (`GOTOOLCHAIN=local`); Go modules are verified against `go.sum`; `sqlc` is pinned to a version; the database image and every base image are pinned to a digest, and CI checks that the images use the Go of `go.mod` and the Bun of `package.json`; locked installs of the JavaScript packages, at the root and in `web/` (`bun install --frozen-lockfile`), each direct one pinned to an exact version; actions pinned to a commit; Dependabot proposes updates as pull requests                                                                                                                                                                                                                         |
| Daily archive job         | exists       | OFCOM's catalogue and file, fetched unattended                                                                                                                                                                                                                                                                                                      | In `swisscoverage-data`: checks the address, dates and checksum format before use, verifies the file's SHA-256 against the catalogue, and passes values to steps through the environment                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| Archive index and files   | exists       | The index of snapshots and the gzipped originals, fetched by `ingest` over HTTPS                                                                                                                                                                                                                                                                    | `backend/internal/archive` checks every value, bounds every download and verifies each file's SHA-256; `ingest` refuses what would rewrite or empty the history. See trust boundary 8                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| Database                  | exists       | The address in `DATABASE_URL`; rows written by `ingest`                                                                                                                                                                                                                                                                                             | Parameterised SQL only, generated from `queries.sql`; the schema constrains every value the parser can return; a snapshot is written in one transaction                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Public API                | exists       | The path, the query parameters and the headers of anonymous requests                                                                                                                                                                                                                                                                                | Every parameter is validated against the contract, unknown ones refused; parameterised SQL only; read-only transactions on connections that refuse writes; every list paginated at 1,000 items, except every current station at once, which the dataset bounds; errors without internals. See trust boundary 4                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| MCP server                | _unverified_ | Tool arguments chosen by an AI model                                                                                                                                                                                                                                                                                                                | Must treat arguments as untrusted, reach data only through the public API, and return API data as data, never as instructions to follow                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| Website server            | exists       | Request paths, a station's identifier among them, the `Accept-Language` header, and responses from the API                                                                                                                                                                                                                                          | A language in the path that is not one of the four answers 404; a station's identifier in the path is checked against the contract's pattern, goes to the API as the contract's path parameter, percent-encoded, and answers 404 when the API knows no such station; `Accept-Language` only chooses among the four; calls go to the origin of `SWISSCOVERAGE_SERVER_API_URL`, or of `SWISSCOVERAGE_API_URL` when it is not set, and to no other, each checked on first use to be http or https without path or credentials, with paths from the contract; each call gives up after 5 seconds; a failed call is logged and the page says only that the data cannot be loaded; Astro escapes every value it renders. See trust boundary 6                                                          |
| Website in the browser    | exists       | Station labels and other strings from the API; the style, tiles, fonts and sprites of the base map; the answers of swisstopo's location search; the filters and the station named in a shared address                                                                                                                                               | React renders every string from the API as text; the map's own layers draw positions and colours only. The browser calls the API at the origin the server gives it, with paths from the contract and no redirects, and gives up after 60 seconds. The base map comes from the one style address in the code; MapLibre draws what it receives and runs none of it. The location search is called at the one address in the code, without credentials or redirects, for ten seconds at most; each result is checked for its shape and for a position inside the map, its HTML label is reduced to text, and five are kept. A shared address only chooses among the values of each vocabulary, unknown ones ignored; the station it names becomes a path parameter of the contract, percent-encoded |

## Trust boundaries

1. **Source file → parser.** The file crosses from the network into the
   project's model. Enforced today in `backend/internal/ofcom`: nothing from
   the file is evaluated, and a file in another reference system is rejected.
   The parser holds the whole file in memory, which is fine for a file someone
   chose to read by hand. The import bounds the size of what it downloads
   before it parses it (boundary 8). A workbook of the antenna database is a
   zip archive: its parser reads it as data, reads the sheet a row at a time,
   and refuses a part that decompresses to more than 256 MB, more than
   524,288 rows, a cell past Excel's last column, XFD, more than 4,194,304
   shared strings, or cells that hold more than 256 MB of text once each
   shared string is put in its place: a few times what OFCOM's largest
   workbook holds. It keeps the first 1,000 warnings, counts the others, and
   quotes at most 100 bytes of a value in each, so that a few kilobytes
   cannot fill the memory of the import that will read it.
2. **Fork → repository.** A pull request crosses when it is merged. Enforced by
   the maintainer's review and by the `check` job. Branch protection on `main`
   is what makes both mandatory. It is a repository setting, not a file: it
   does not show in a diff, so confirm it is in place when it matters.
3. **Repository → published artefact.** A commit crosses when CI publishes
   its images. Enforced in `.github/workflows/ci.yml`: `publish` runs on a
   push to `main` only, after `check`, and is the only job whose token can
   write packages. The images it pushes are the ones the `images` job of
   the same run built and ran, passed as an artifact; a pull request's run
   never saves one. `release` runs after it, and tags a version only in the
   run of the version's own commit, once its images are published. Who may
   push to `main` is branch protection's (boundary 2).
4. **Internet → API.** Requests cross into SQL queries. Enforced today in
   `backend/internal/api` and the `serve` command, and exposed to the
   internet at the public cluster's address:
   - every parameter is validated against the types the contract comes from:
     ranges, vocabularies, lengths, and the pairs that go together, such as a
     point's latitude and longitude. NaN and infinities are refused. An
     unknown parameter is refused too, and so are one given twice, one left
     empty and a query string that does not decode;
   - values reach SQL as parameters of the queries of `queries.sql`, never in
     the text of a query;
   - every list is paginated, at most 1,000 items, and a search around a point
     reaches 50 km at most. The list of every current station is the one
     unbounded response, by design: the dataset bounds it, at about 6 MB;
   - the database stops a statement after 10 seconds, and the API a request
     after 20. Headers have 10 seconds to arrive, and 16 KB at most;
   - an error that the client cannot act on is logged and answered without
     its details;
   - responses are held in memory to compute their ETag, which their bounds
     make safe.

   What this does not cover: there is no rate limit. Each request that is not
   answered by a cache is built in full, a 304 included, and the list of every
   station costs about half a second of the database's time. Without a cache
   in front, a client that asks for it in a loop can make the API slow for
   everyone. Cloudflare limits the requests of each address to `/v1/` with
   one rate limiting rule, 30 in 10 seconds, tried on 30 November 2026:
   past it, the API answered 429 for about 15 seconds, and the website
   went on answering. It caches no response of the API at first, until
   measurements say whether it should, except the rare station whose label
   ends like a file name, which Cloudflare may keep the 5 minutes its
   response allows ([decision 32](../decisions.md)). That
   limit covers only what comes through this domain at Cloudflare. The
   origin accepts Cloudflare alone (boundary 7), but any of Cloudflare's
   customers can point a domain of theirs at the origin's address, and
   pass without this limit: accepted, as decision 36 rejects tying the
   origin to Cloudflare's client certificates.
5. **API → database.** Each program connects with a role of its own,
   created and granted by `0004_roles.sql`, and tested in
   `backend/internal/store/roles_test.go`. The API's,
   `swisscoverage_api`, can only read what it serves: its connections also
   refuse to write (`default_transaction_read_only`), and it reads in
   read-only transactions, but the role is what holds against a bug in the
   program. It is the only service exposed to the internet that connects to
   the database. The import's, `swisscoverage_ingest`, adds snapshots, sites
   and periods, and may change no column of what it recorded but the end of
   a period, nor delete anything: the database refuses that it edit what a
   period says. That it ends only periods that are open, and loads the
   snapshots in order, is the import's own guarantee (`LoadSnapshot`, under
   its lock), not the role's. The migrations run as the owner of the
   schema. Neither the import nor the migrations is reachable from the
   internet. Locally, `deploy/compose.yaml` gives each its role, with
   passwords written in `deploy/local-roles.sql`, for a database this machine
   alone reaches. In a cluster, the passwords are secrets of the namespace,
   created there, which the charts only name, and every connection is over
   TLS: checked in the throwaway cluster of CI, and in the public one,
   where `deploy/cluster/setup.sh` created them. `/readyz` lets whoever reaches the
   API make it ask the database whether it answers, a ping that costs less
   than any request of the API; it says nothing of why, and is never
   cached. In a cluster, the Gateway does not route it: only the
   website's pods and Kubernetes' own probes reach it.
6. **MCP server and website → API.** Both call the public API like any third
   party. Neither may hold database credentials, so a flaw in either exposes
   nothing the API does not already publish. Enforced today for the website,
   which is a separate program in `web/`, with no database driver among its
   dependencies: it reaches the API at one origin, set by whoever runs it, and
   nothing a visitor sends changes that origin or adds a path outside the
   contract. The browser reaches the public origin. The server's own,
   `SWISSCOVERAGE_SERVER_API_URL`, may be an address inside the cluster, and
   is never sent to a browser: a test checks the home page for it. What this does not cover
   yet: the website sends no security headers of its own, such as a Content
   Security Policy, which the deployment did not add. A policy must allow
   the API's origin, the base map's and the location search's
   (`api3.geo.admin.ch`). _Unverified_
   for the MCP server: it ships in the same image as the API, the import and
   the migrations, so this holds only if each deployment gets its own
   credentials and network access, and if the MCP package cannot import the
   database code.
7. **Internet → Cloudflare → cluster.** Cloudflare terminates visitors'
   TLS and forwards requests to the cluster. It sees all visitor traffic,
   and a response it caches is served without reaching the cluster.
   Nothing private may ever be sent with a header that allows caching, and
   the cluster accepts traffic only from where it is meant to come. The API
   sends `Cache-Control: public` on successful responses, which hold public
   data only, and `no-store` on errors; the website sends `no-cache` on its
   pages and `no-store` on its errors (`web/src/middleware.ts`). Cloudflare
   checks the origin's certificate, from Let's Encrypt, in Full (strict)
   mode, a certificate browsers trust too, so the origin can serve them
   directly once any restriction to Cloudflare is lifted
   ([decisions 32 and 33](../decisions.md)). The origin
   accepts only Cloudflare's addresses, through the allowed sources of
   Infomaniak's load balancer, which applies them; lifting it needs
   nothing from Cloudflare ([decision 36](../decisions.md)). The client's
   address does not reach the cluster: the load balancer replaces it with
   its own.
8. **Archive → import.** The import reads the archive's index and files.
   That repository's workflow pushes to its `main` branch with a write token
   and without review, so the import treats the archive as untrusted input.
   Enforced today in `backend/internal/archive` and in the `ingest` command:
   - every value of the index is checked against a strict pattern, and the
     two that become part of an address cannot contain a path or a host;
   - the index, the compressed file and the decompressed file are each read up
     to a fixed size;
   - a file is parsed only when its SHA-256 is the one the index gives, and
     loaded only when its number of sites is too;
   - what is loaded must be the beginning of the index: a loaded snapshot
     whose checksum changes there, one that the index no longer lists, and a
     snapshot older than what is loaded each stop the import;
   - a file with less than half the sites published before it is not loaded
     until a person allows it, by naming that snapshot's publication time.
     Sites are counted once each, so repeating a site does not hide a loss;
   - a snapshot dated more than a day in the future is not loaded.

   What this does not cover: whoever can push to the archive can publish an
   index and a file that agree with each other. The checksum proves the file
   is the one the index describes, not that OFCOM published it. That
   comparison is made once, by the archive's job, against OFCOM's catalogue.

## Sensitive data flows and privileged actions

- **Little personal data.** The datasets describe infrastructure, not people.
  Operators are legal entities, and site locations are published by OFCOM.
- **Data from Freedom of Information requests.** The detailed antenna
  database may be published within copyright and data protection law. Its
  columns were checked on 5 December 2026: one of Swisscom's 10,919 addresses
  names a person, as the designation of a farm, and the maintainer decided to
  publish it as OFCOM delivered it. The workbooks, as OFCOM sends them, name
  the people who created and last saved them, and the folder they were saved
  in names a user: the archive keeps them without either
  ([decision 41](../decisions.md)), and they are not published. The samples
  under `backend/internal/ofcom/testdata` come from the archived copies.
  Check each new column and each new delivery for personal data before
  publishing it ([data-sources.md](../data-sources.md)).
- **The address of the database is a credential.** `DATABASE_URL` holds a
  password. The program reads it from the environment only, never from an
  argument, and never prints it itself. The errors of the driver are shown,
  and the driver hides the password of an address it can read: tests check
  it for a failed connection and for an address with a wrong port. A password
  that is not percent-encoded can make the address unreadable in a way that
  shows part of it, on the terminal of whoever typed it.
- **Privileged actions.** Today: merging to `main`, changing workflows or
  repository settings, the archive workflow's pushes and release uploads in
  `swisscoverage-data` (`contents: write`), running `migrate` or `ingest`,
  which change whatever database `DATABASE_URL` names, and publishing the
  images, which the `publish` job does, tagging a release, which the
  `release` job does once the maintainer merges its pull request, and
  anything against the public
  cluster: with its administrator kubeconfig, which the maintainer keeps
  and which `AGENTS.md` limits, and with GitHub's access, which may upgrade
  the release `swisscoverage` and nothing else. Its Role reads no Secret,
  changes no resource of the database, grants no right, and acts in no other
  namespace. A workload can read any Secret of its namespace, which holds
  the database's too: an admission policy (`deploy/cluster/github-policy.yaml`)
  lets the account's workloads run the project's images only, as the
  chart runs them: their own command, its arguments, the archive it names
  and the database's address with TLS checked. They read the passwords of
  the owner, the import and the API and the authority's certificate, and
  nothing else, such as the backups' key or the authority's private key. Through the migrations it runs, the
  account remains the schema's owner, as deploying them requires, and it
  decides how many pods run and what they request: it can take the site
  down, as any deployment can, which the protected environment of the
  deployment workflow guards. Its pods cannot preempt the database's. That
  access is the secret `KUBECONFIG` of the environment `production`, which
  only a run of the workflow Deploy on `main` reads, once the maintainer
  has approved it, and only in its step that deploys, where it is written
  to a file the runner's user alone reads and deleted when the step ends.
  The workflow deploys images by their digest, from a commit of `main` that
  CI published: the digest that the commit's tag names when the run starts,
  which only `publish` writes, and which a tag moved later does not
  change.
  The Kubernetes API of the cluster answers on the internet, protected by
  those credentials ([decision 37](../decisions.md)): GitHub's runners,
  whose addresses vary, would not pass a list of addresses.

## Accepted risks and exclusions

- **Antenna locations are public.** The project does not treat republishing
  OFCOM's open data as a risk it must mitigate.
- **Upstream errors are republished.** The project does not correct OFCOM's
  data. It documents known quirks in [data-sources.md](../data-sources.md).
- **A single maintainer.** A compromised maintainer account defeats every
  control here. Mitigated outside the repository, by account security.
- **A third party behind the search.** What a visitor types in the search,
  from three characters, goes from their browser to swisstopo's location
  search, with their IP address, which the Federal Administration logs.
  Accepted because the federal register of addresses is the source, and a
  relay through the site's server would add a service and concentrate every
  visitor's requests on one address ([decision 27](../decisions.md)).
  Nothing is sent before the visitor types.
- **A third party behind the map.** Each visitor's browser asks OpenFreeMap,
  through Cloudflare, for the tiles of the area they look at, which reveals
  their address and the area to that service. Accepted because the map needs
  a base map and the project has no tile server; OpenFreeMap keeps no IP
  address in its access logs, except for a while during an incident
  ([data-sources.md](../data-sources.md)). A
  self-hosted OpenFreeMap removes the third party, if that becomes needed.
- **Images without signature or provenance.** A tag on `ghcr.io` can be
  replaced by whoever can write the packages: the maintainer and the
  `publish` job. The workflow Deploy names each image by the digest its
  commit's tag has when the run starts, which the summary of `publish`
  lists and the summary of Deploy shows, but checks no signature: a tag
  replaced before then is what it deploys. Accepted while only the
  maintainer and `publish` can write the packages. A
  package that the registry creates is private until the maintainer makes it
  public, a setting that does not show in a diff.
- **A third party in front of the site.** Putting Cloudflare in
  front means trusting it with visitor traffic and with the availability of
  the site. Accepted because the data is public; to be reconsidered if the
  project ever handles personal data.
