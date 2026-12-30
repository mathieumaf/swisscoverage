# Threat model

What swisscoverage protects, from whom, and where. It is the context for
security review, and explains the promises of [SECURITY.md](../../SECURITY.md).

Update it in the pull request that changes exposure, identity, data access or
privileged operations: adding the MCP server, a deployment, or a new way to
read the archive.

## In short

- **Public data only.** No users, no accounts, no stored personal data.
- **One door to the data:** the read-only public API. The website and the
  future MCP server are clients like any other.
- **The import trusts nothing** it downloads, and only moves history forward.
- **Production changes need the maintainer:** merges, releases and every
  deployment wait for their approval.

## System

**Exists today**

| Part                               | Security-relevant facts                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Parser, `backend/internal/ofcom`   | Pure Go, standard library only: no network, files, database or environment. Reads the public GeoJSON and the antenna workbooks                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `parse`                            | Reads one file or stdin, prints the result. Writes nothing, holds no credentials                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `migrate`                          | Changes the schema of the database in `DATABASE_URL`, and loads the boundaries the program holds. Downloads nothing                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `ingest`                           | Reads the archive over HTTPS, writes to the database                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `serve`                            | The public, read-only API, and probes `/livez`, `/readyz`. Listens on `127.0.0.1:8080` unless told otherwise                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `openapi`                          | Prints the contract. Reads nothing                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| Archive reader, `internal/archive` | Treats the archive's index and files as untrusted                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Store, `internal/store`            | Parameterised SQL from `queries.sql`, generated into Go. No query built from strings                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| API, `internal/api`                | Huma validates each request against the contract's types. Reads through the store only                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| Website, `web/`                    | Astro server on Bun; calls the API at `SWISSCOVERAGE_SERVER_API_URL`, else `SWISSCOVERAGE_API_URL` (default `http://127.0.0.1:8080`). No credentials, no database. Locally `127.0.0.1:4321`. In the browser, the map calls the API, OpenFreeMap (`tiles.openfreemap.org`) and swisstopo's search (`api3.geo.admin.ch`)                                                                                                                                                                                                                                                                                        |
| `deploy/compose.yaml`              | Local database, this machine only, credentials in the file, nothing that cannot be reloaded                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| CI, `.github/workflows/ci.yml`     | Runs on every pull request and on `main`, read-only, except `publish` and `release`. Formatting, `go vet`, generated code current, backend tests on a real database, lint, website type checks, tests and build; builds both images and runs them against an empty database, checking each stops on SIGTERM. The `check` job gathers every validation job and is the only required check; `publish` and `release` run after it                                                                                                                                                                                |
| Images                             | `backend` (distroless static) and `web` (Bun distroless). No shell, unprivileged user, bases pinned by digest; `.dockerignore` limits the context to `backend/`, `web/`, `openapi.json`                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `publish` job                      | On `main` after every check: pushes the images the same run built and ran, tagged with the commit (and `X.Y.Z` for a release). The only job with `packages: write`. Checks out the commit and its parent without credentials, only to read `.release-please-manifest.json`, whose version must be `X.Y.Z`                                                                                                                                                                                                                                                                                                     |
| `release` job                      | After `publish`, on `main`: release-please, pinned to a commit, with `contents`, `issues`, `pull-requests: write` and the workflow's token. Tags `vX.Y.Z` only in the run of the release's own commit. Its pull request's checks run once the maintainer approves them. The token can open pull requests through a repository setting ("Allow GitHub Actions to create and approve pull requests"), which also lets a workflow approve one: harmless while branch protection requires no approval. It cannot push to `main`. A release deploys nothing                                                        |
| Helm charts, `deploy/charts`       | CloudNativePG database; migrations as a job before each upgrade. No password in the charts: they name secrets created in the cluster. TLS with `sslmode=verify-full` everywhere, non-TLS refused. Containers unprivileged, no service account token, read-only root. Backups with their own key. API and website twice each, behind a Gateway: HTTPS only, HTTP redirects, the API host serves `/v1` only. Network policies: database ← API, import, migrations; API ← Gateway, website; website → API only; import → database and HTTPS. CI installs and checks them in kind, operators verified by checksum |
| Public cluster, `deploy/cluster`   | Infomaniak. The load balancer accepts Cloudflare alone; Let's Encrypt certificate. Deployed by the workflow Deploy after approval                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Cloudflare                         | DNS and proxy for every public hostname. Full (strict). Caches static files, follows `Cache-Control`, rate-limits the API                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Archive, `swisscoverage-data`      | Another repository. A scheduled workflow downloads OFCOM's file, commits it, indexes it and attaches the original to a release. Its changes bypass this repository's review and CI                                                                                                                                                                                                                                                                                                                                                                                                                            |

**Planned** (_unverified_ until the code exists): the MCP server, the `mcp`
command of the same program, a client of the public API with no database
access.

## Assets

| Asset                         | Why it matters                                                                                                                                                                                                                                             |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Integrity of published data   | Republished under OFCOM's name; wrong data misleads                                                                                                                                                                                                        |
| The archive of daily files    | Cannot be downloaded again: a lost or altered day is lost for good                                                                                                                                                                                         |
| The repository and its CI     | Whoever controls them controls what is built and published                                                                                                                                                                                                 |
| Release and deployment access | The `GITHUB_TOKEN` of `publish` (images) and `release` (tags, releases, the release pull request); the cluster's admin kubeconfig (maintainer's machine only); GitHub's access (upgrades the programs in their namespace), in the environment `production` |
| Availability of the API       | _Unverified._ Others will build on it                                                                                                                                                                                                                      |

## Actors

| Actor                    | Trust                                                                               |
| ------------------------ | ----------------------------------------------------------------------------------- |
| Anonymous internet users | Untrusted. Reach the API and the map, and later the MCP server                      |
| Contributors             | Untrusted until their pull request is reviewed and merged                           |
| The maintainer           | Trusted. Merges, releases, deploys                                                  |
| Automation               | Dependabot and workflows: trusted only within their declared permissions            |
| Upstream publishers      | OFCOM, package registries: trusted for what they claim to be, not to be well formed |

## Entry points

| Entry point          | Input                                                                   | Handling                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| -------------------- | ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| OFCOM file           | GeoJSON, ~28 MB                                                         | Shape and reference system validated; strings are data; unknown labels become warnings                                                                                                                                                                                                                                                                                                                                                                                            |
| OFCOM workbooks      | `.xlsx` up to ~30 MB, archived without author names                     | Headers checked; several sheets or 1904 dates refused; parts, rows, shared strings, text values and warnings bounded (boundary 1); strings are data                                                                                                                                                                                                                                                                                                                               |
| Samples in the repo  | JSON and workbooks under `testdata/`                                    | Reviewed for provenance (`AGENTS.md`); parsed like any file                                                                                                                                                                                                                                                                                                                                                                                                                       |
| Fork pull requests   | Code, workflows, lockfiles                                              | CI on `pull_request`, `contents: read`, no secrets; workflows and dependencies are High risk                                                                                                                                                                                                                                                                                                                                                                                      |
| Dependencies         | Go toolchain, `pgx`, Huma, `sqlc`, images, actions, Biome, web packages | `GOTOOLCHAIN=local` with the Go of `go.mod`; modules checked against `go.sum`; `sqlc` pinned; images pinned by digest, and CI checks their Go and Bun; `bun install --frozen-lockfile`, direct packages pinned exactly; actions pinned to a commit; Dependabot proposes updates                                                                                                                                                                                                   |
| Archive job          | OFCOM's catalogue and file, unattended                                  | In `swisscoverage-data`: address, dates and checksum format checked; SHA-256 verified against the catalogue; values passed to steps through the environment                                                                                                                                                                                                                                                                                                                       |
| Archive index, files | Fetched by `ingest` over HTTPS                                          | Every value checked, every download bounded, SHA-256 verified; history never rewritten or emptied (boundary 8)                                                                                                                                                                                                                                                                                                                                                                    |
| Database             | `DATABASE_URL`; rows from `ingest`                                      | Parameterised SQL only; the schema constrains every value; one transaction per snapshot or workbook                                                                                                                                                                                                                                                                                                                                                                               |
| Public API           | Path, query, headers of anonymous requests                              | Validated against the contract, unknown parameters refused; parameterised SQL; read-only transactions on read-only connections; lists capped at 1,000 (the full station list, the cells' file and the changes are bounded by the dataset, the counts over time by the number of snapshots); errors without internals (boundary 4)                                                                                                                                                 |
| MCP server           | _Unverified._ Tool arguments chosen by an AI model                      | Must treat them as untrusted, reach data only through the API, and return data as data, never as instructions                                                                                                                                                                                                                                                                                                                                                                     |
| Website server       | Paths, station ids, `Accept-Language`, API responses                    | Unknown language → 404; station id checked against the contract's pattern, percent-encoded, 404 when unknown; `Accept-Language` only picks among four; a period's days are read as dates and kept within the archive's; calls go only to the configured origin (http/https, no path or credentials) with contract paths; 5 s timeout; failures logged, the page says only that data cannot be loaded; Astro escapes every value (boundary 6)                                      |
| Website in browser   | API strings, base map, swisstopo answers, shared addresses              | React renders API strings as text; map layers draw positions and colours only. API calls: origin from the server, contract paths, no redirects, 60 s. Base map from the one style address; MapLibre runs nothing it receives. swisstopo: one address, no credentials or redirects, 10 s, results shape-checked, positions inside the map, HTML label reduced to text, five kept. A shared address only selects known values; its station becomes a percent-encoded path parameter |

## Trust boundaries

1. **Source file → parser.** Nothing is evaluated; another reference system is
   refused. The parser holds the whole file in memory; the import bounds the
   download first (boundary 8). A workbook is a zip read as data, one row at a
   time. Refused: a part over 256 MB decompressed, over 524,288 rows, a cell
   past column XFD, over 4,194,304 shared strings, over 256 MB of cell text,
   or a text value it keeps (A, B, C, M, N, Q) over 1,000 characters once
   Excel's escapes are read; the refusal gives the value's row, column and
   length, not the value. It keeps 1,000 warnings, counts the rest, and quotes
   at most 100 bytes of a value each.
2. **Fork → repository.** Crossed at merge. Enforced by review and the `check`
   job, made mandatory by branch protection on `main`, a repository setting
   that no diff shows: confirm it when it matters.
3. **Repository → published artefact.** `publish` runs on a push to `main`
   only, after `check`, and alone can write packages. It pushes the images the
   same run's `images` job built and ran; a pull request's run never saves
   one. `release` runs after it and tags a version only in that version's own
   run.
4. **Internet → API.**
   - Every parameter validated: ranges, vocabularies, lengths, pairs such as
     latitude and longitude. NaN and infinities, unknown, repeated or empty
     parameters, and undecodable query strings are refused.
   - Values reach SQL only as parameters of `queries.sql`.
   - Lists capped at 1,000 items; a point search reaches 50 km at most. The
     full station list (about 6 MB) is unbounded, by design, like the changes
     between two days: at most every site of both snapshots, so about 26 MB at
     566 bytes each if not one were the same. The archive's first month is
     2 MB, in 0.25 s, half the time of the station list
     ([decision 52](../decisions.md#52-changes-between-two-days-moves-recognised)).
     The same stations as CSV are 7.2 MB, in 0.23 s, for about the memory of
     the GeoJSON list: 368 MB at its peak for eight at once, three times over,
     against 325 MB, and 446 MB for twenty, against 449 MB. Their labels are
     OFCOM's text: one that starts like a formula gets an apostrophe before
     it, so that a spreadsheet that reads the commas does not run it. One
     that splits lines on semicolons could still run a formula inside a
     label, which only OFCOM's file can bring: accepted
     ([decision 57](../decisions.md#57-every-station-as-a-table-in-one-file)).
     Every cell as CSV is 132 MB, 17 MB gzipped, and takes 5 s to make. It is
     made once for each state of the data, one at a time, apart from the
     requests, and kept gzipped for all of them: repeating the request, or
     giving up on it, begins no other. It takes one connection to the database
     while it is made, and none while it is sent. Memory peaked at 126 MB for
     twenty downloads at once, and 413 MB with eight of every station after
     them (`TestDownloadCellsMadeOnce`). That is OFCOM's data: a workbook of
     texts as long as the parser keeps would make a larger file, and reaches
     the database only through the archive (boundary 8). What bounds the
     traffic is Cloudflare's rate limit, 17 MB a request, not its cache, which
     a query of only `&`, read as no parameter, goes around. Its addresses, notes, codes and
     diagrams are the operators' text, with the same guard as the labels and
     the same limit
     ([decision 58](../decisions.md#58-every-cell-as-a-table-made-once-and-shared)).
     The counts over time grow with each snapshot, usually one a day, by about 1.2 KB:
     35 KB and 0.03 s for the first month
     ([decision 54](../decisions.md#54-counts-over-time-in-one-response-and-one-table)).
     Their CSV holds times, checksums, counts and the contract's own words,
     no text from the file, so no cell a spreadsheet could run as a formula.
     Nor does that of the cells' counts, whose file names the archive reader
     checks. Counting reads every cell of the latest files, about 0.05 s, for
     an answer of 2 KB
     ([decision 56](../decisions.md#56-cells-per-operator-from-each-ones-latest-file)).
     Counting per canton and municipality takes 0.6 to 2 s: one request does
     it for a snapshot, the others wait without a connection, then read the
     counts kept in memory, a few megabytes. The largest answer, the table of
     municipalities, is 2.7 MB. Its names are
     swisstopo's, from a file reviewed with the code
     ([decision 59](../decisions.md#59-cantons-and-municipalities-from-the-position)).
     A page of 1,000 cells is about 0.9 MB, built in about 0.3 s. A cell has
     at most about 7,000 characters of text (boundary 1: five columns of
     1,000, the code's two parts, a canton, and in a search the station's
     identifier, which holds the code), and JSON escapes a character into 6
     bytes at most, so a page is at most about 43 MB. Built from values made
     to escape that way, one took about 220 MB of memory at its peak, against
     the API pod's 512 MiB.
   - The cells' tiles take zooms 6 to 14 and a column and row within the
     zoom's grid, nothing else. Like the station list, a tile is bounded by
     the dataset, not by a limit: the heaviest, zoom 6, holds the whole
     country, about 590 KB (135 KB gzipped) and 0.8 to 1.7 s of database
     time on a laptop, nearly all in the statement that builds it, which
     stops at 10 s like every other
     ([decision 49](../decisions.md#49-cells-tiles-a-point-per-cell-then-per-position)).
     Tiles below zoom 12 are made two at a time, the others waiting their
     turn, so repeating the heaviest takes two of the pool's connections at
     most, not those of the other answers and the readiness probe
     (`TestWideTilesWaitTheirTurn`).
     Its text is file names, codes and station labels, in binary, never
     escaped.
   - Statements stop at 10 s, requests at 20 s. Headers get 10 s and 16 KB.
   - Errors a client cannot act on are logged and answered without details.
   - Responses are held in memory for their ETag, safe given their bounds; the
     cells' file, the largest, once for every request.

   **Not covered:** the API itself has no rate limit, and every uncached
   request is built in full (the full list costs about 0.5 s of database
   time). Cloudflare limits `/v1/` to 30 requests per 10 s per address
   (tested 30 Nov 2026: 429 for about 15 s, the website unaffected). It caches
   no API response, except the CSV files and rare stations whose
   label ends like a file name, for 5 minutes ([decision 32](../decisions.md)). Another Cloudflare customer
   could point a domain at the origin and bypass the limit: accepted
   ([decision 36](../decisions.md)).
   The website's server calls the API inside the cluster, so the limit does
   not count what its pages ask for: the counts of the home page (about 40 ms
   on a laptop), the counts over time of the page of statistics (about 30 ms
   for 30 snapshots), its counts of cells (about 50 ms), its counts by canton
   and municipality (about 10 ms; locating the sites, once per snapshot, takes
   up to 2 s: one request at a time does it, to the end even when its client
   leaves), a station and its cells, and the comparison of two days (about
   0.1 s over a month). Each web
   server asks for two comparisons and two counts of cells at a time, 20 more
   of each wait, and beyond that the page says that the data cannot be loaded
   (`web/src/api/turns.ts`).
   Before the map loads the cells' tiles, `/v1/cells/tiles/` leaves the rate
   limit, and Cloudflare caches each tile for the 5 minutes it allows
   (decision 49): about 8,000 tiles hold cells, 4,515 of them at zoom 14,
   and a request that misses the cache costs the database up to about 2 s
   on a laptop; each statement stops at 10 s, the request at 20 s.

5. **API → database.** One role per program (`0004_roles.sql`, then
   `0005_cells.sql` for the cells, tested in `store/roles_test.go`).
   - `swisscoverage_api` can only read; its connections also refuse writes
     (`default_transaction_read_only`) and it reads in read-only transactions, but the role is what holds
     against a bug. It is the only internet-facing program with database
     access.
   - `swisscoverage_ingest` adds snapshots, sites and periods, may change only
     a period's end, and deletes nothing. It adds files of cells and their
     cells, and changes none. Ending only open periods, in order,
     is the import's own guarantee (`LoadSnapshot`, under its lock).
   - Migrations run as the schema owner. Neither they nor the import are
     reachable from the internet.
   - Locally, passwords are in `deploy/local-roles.sql`. In a cluster, they
     are secrets created there, which the charts only name, and every
     connection is TLS, verified against the cluster's own CA.
   - `/readyz` pings the database, says nothing of why it fails, and is never
     cached. The Gateway routes only `/v1`, so the internet cannot reach it;
     inside the cluster, the network policy admits the Gateway's proxies and
     the website's pods to the API's port, and Kubernetes probes it.
6. **Website and MCP server → API.** Both call the public API like any third
   party, without database credentials, so a flaw exposes nothing the API does
   not publish. The website has no database driver, reaches one origin set by
   its operator, and no visitor input changes that origin or adds a path
   outside the contract. `SWISSCOVERAGE_SERVER_API_URL` is never sent to a
   browser (a test checks the home page).
   **Not covered:** the website sends no security headers such as a CSP yet;
   one must allow the API, the base map and `api3.geo.admin.ch`.
   _Unverified_ for the MCP server: it shares the API's image, so this holds
   only if its deployment gets its own credentials and network access, and
   its package cannot import database code.
7. **Internet → Cloudflare → cluster.** Cloudflare terminates TLS and sees all
   traffic, and may serve cached responses. Nothing private may be sent with a
   cacheable header: the API sends `public` on success and `no-store` on
   errors; the website `no-cache` on pages and `no-store` on errors
   (`web/src/middleware.ts`). Full (strict) with a Let's Encrypt certificate
   browsers also trust ([decisions 32, 33](../decisions.md)). The load
   balancer accepts Cloudflare's addresses alone, and lifting that needs
   nothing from Cloudflare ([decision 36](../decisions.md)). The client's
   address does not reach the cluster.
8. **Archive → import.** The archive's workflow pushes to its `main` without
   review, so it is untrusted:
   - every index value matches a strict pattern; the two that enter an address
     cannot hold a path or a host;
   - the index, the compressed and the decompressed file are each size-capped;
   - a file is parsed only if its SHA-256 matches the index, and loaded only if
     its site count does too;
   - loaded snapshots must be the start of the index: a changed checksum, a
     delisted snapshot, or an older one stops the import;
   - a file with less than half the previous sites waits until a person
     allows it by its publication time; repeated sites count once;
   - a snapshot dated more than a day ahead is not loaded;
   - the deliveries' index of the antenna database, which arrives through a
     pull request, is checked the same way, a field it does not know or
     given twice refused; a workbook is capped at 64 MB and parsed only if
     its SHA-256 matches, and loaded only if its rows match the index and
     its cells name no other operator. Conflicting lines, a state after the
     day received, or a day received more than a day ahead stop that
     workbook; so does one with less than half the rows of its baseline, or
     cells for less than half its rows, until a person allows it by its
     SHA-256 ([decision 45](../decisions.md)). A workbook refused stops only
     itself: the others load, then the import fails naming it.

   **Not covered:** whoever can push to the archive can publish a matching
   index and file. The checksum proves the file is the indexed one, not that
   OFCOM published it; that is checked once, by the archive's job, against
   OFCOM's catalogue.

## Sensitive data and privileged actions

- **Little personal data.** The datasets describe infrastructure; operators
  are companies, and positions are published by OFCOM.
- **Freedom of Information data.** One of Swisscom's 10,919 addresses names a
  person, as a farm's designation; the maintainer decided to publish it as
  delivered. Workbooks as sent name their authors and a user's folder: the
  archive removes both ([decision 41](../decisions.md)), and `testdata`
  comes from the archived copies. Check every new column and delivery for
  personal data before publishing ([data-sources.md](../data-sources.md)).
- **`DATABASE_URL` is a credential.** Read from the environment only, never
  an argument, never printed by the program. The driver hides the password in
  its errors (tested). A password that is not percent-encoded can make part of
  it show, on the terminal of whoever typed it.
- **Privileged actions:** merging to `main`; changing workflows or settings;
  the archive workflow's pushes and uploads (`contents: write`); `migrate`
  and `ingest` against whatever `DATABASE_URL` names; `publish`; `release`,
  once the maintainer merges its pull request; anything against the public
  cluster.
- **The public cluster.** The admin kubeconfig stays with the maintainer,
  limited by `AGENTS.md`. GitHub's access may upgrade the release
  `swisscoverage` and nothing else: its Role reads no Secret, leaves the
  database's resources alone, grants nothing, and acts in no other namespace.
  Helm's records are ConfigMaps. But a workload can read any Secret of its
  namespace, the database's included, so an admission policy
  (`deploy/cluster/github-policy.yaml`) is what bounds the account: its
  workloads run only the project's images, as the chart runs them (their own
  command, its arguments, the archive it names, and the database's address
  with TLS checked), and read only the passwords of the owner, the import and
  the API and the CA certificate, not the backup key or the CA's private key.
  Through the migrations it is still the schema owner. It decides how many
  pods run and what they request, so it can take the site down, as any
  deployment can; its pods cannot preempt the database's. That access is
  the secret `KUBECONFIG` of `production`, read only by an approved run of
  Deploy on `main`, in its deploy step, written to a file only the runner's
  user reads and deleted after. Deploy uses the image digest the commit's tag
  names when the run starts, which only `publish` writes. The Kubernetes API
  answers the internet, protected by these credentials
  ([decision 37](../decisions.md)).

## Accepted risks

- **Antenna locations are public.** Republishing OFCOM's open data is not a
  risk to mitigate.
- **Upstream errors are republished.** The project does not correct OFCOM;
  known quirks are in [data-sources.md](../data-sources.md).
- **One maintainer.** A compromised maintainer account defeats every control
  here; mitigated by account security.
- **swisstopo sees searches.** From three characters, what a visitor types
  goes with their IP to swisstopo, which logs it. Accepted: it is the federal
  address register, and a relay would concentrate every visitor on one
  address ([decision 27](../decisions.md)).
- **OpenFreeMap sees the area viewed.** Accepted: the map needs a base map,
  and OpenFreeMap keeps no IP in access logs except during incidents.
  Self-hosting removes it if needed.
- **Images have no signature or provenance.** Whoever can write packages (the
  maintainer and `publish`) can replace a tag. Deploy resolves the digest the
  commit's tag names when its run starts, and shows it, but checks no
  signature: a tag replaced before then is what it deploys. Accepted while
  only the maintainer and `publish` can write the packages. A new package on the registry is
  private until the maintainer makes it public, a setting no diff shows.
- **Cloudflare in front.** Trusted with traffic and availability, since the
  data is public. Reconsider if the project ever handles personal data.
