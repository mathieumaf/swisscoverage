# swisscoverage

An open map, API and MCP server for mobile network antennas in Switzerland,
built on OFCOM's open data.

| Part     | Where                  | State                                                                         |
| -------- | ---------------------- | ----------------------------------------------------------------------------- |
| Backend  | `backend/` (Go)        | The `swisscoverage` program: `serve`, `openapi`, `parse`, `migrate`, `ingest` |
| Database | PostgreSQL + PostGIS   | Schema and import in `backend/internal/store`                                 |
| API      | `backend/internal/api` | Public, read-only; contract in `openapi.json`                                 |
| Website  | `web/` (Astro, TS)     | Server-rendered; the map, a page per station, what changed, statistics        |
| Images   | `*/Dockerfile`         | Published by CI from `main`                                                   |
| Deploy   | `deploy/`              | Helm charts; public cluster at Infomaniak, via the workflow Deploy            |
| MCP      | —                      | Planned                                                                       |

Read before you act:

| Doc                    | Read it before                                        |
| ---------------------- | ----------------------------------------------------- |
| `docs/architecture.md` | adding a module, a command or a dependency            |
| `docs/decisions.md`    | proposing another language, framework or service      |
| `docs/roadmap.md`      | picking work; it says what "done" means for each step |
| `docs/data-sources.md` | touching a parser or adding data                      |

Everything in the repository and on GitHub is written in English.

## Proof

Needs the Go of `backend/go.mod`, Bun 1.5.0 and Docker. Run
`bun install --frozen-lockfile` at the root and in `web/`, then start the local
database (it holds nothing that cannot be reloaded):

```sh
docker compose -f deploy/compose.yaml up -d --wait
```

A change is good when each command exits 0 and prints what is expected:

| Command                 | Run in     | Proves                                                    | Expected                     |
| ----------------------- | ---------- | --------------------------------------------------------- | ---------------------------- |
| `CI=true go test ./...` | `backend/` | the tests, database ones included; `openapi.json` current | prints `ok` for each package |
| `go vet ./...`          | `backend/` | no suspicious construct                                   | prints nothing               |
| `gofmt -l .`            | `backend/` | Go formatting                                             | prints nothing               |
| `go mod tidy -diff`     | `backend/` | `go.mod` and `go.sum` match the imports                   | prints nothing               |
| `go generate ./...`     | `backend/` | generated query code is current                           | `git status` shows no change |
| `bun run check`         | the root   | lint and format of Markdown, JSON, YAML, TypeScript       | prints `No fixes applied.`   |
| `bun run generate`      | `web/`     | the website's types match `openapi.json`                  | `git status` shows no change |
| `bun run check`         | `web/`     | type checks, `.astro` included                            | prints `0 errors`            |
| `bun test`              | `web/`     | the website's tests                                       | prints `0 fail`              |
| `bun run build`         | `web/`     | production build                                          | prints `Complete!`           |

- Without `CI=true`, database tests are **skipped** when the database is down,
  and `go test` still prints `ok`. That proves nothing. Each test gets its own
  database, dropped at the end.
- `gofmt -l .` exits 0 even when it lists files: read its output. `gofmt -w .`
  and `bun run format` fix formatting.

### Try a change against real data

| Change to              | Run                                                                                    | Expected                                                                                                                                                                                  |
| ---------------------- | -------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Parser, public file    | [parse today's file](#parser)                                                          | about `23000 stations, 0 warnings`, then counts per operator, kind, technology                                                                                                            |
| Parser, workbooks      | [parse a workbook](#parser)                                                            | Swisscom `116412 cells, 0 warnings`; Sunrise `60454 cells, 0 warnings`; Salt `72362 cells, 0 warnings`; then counts per operator, technology, band, kind, and the rows that repeat a cell |
| Parser, no side effect | `swisscoverage parse -json <file>` before and after, diff                              | no difference                                                                                                                                                                             |
| Parser golden files    | `go test ./internal/ofcom -update` in `backend/`                                       | its diff is part of the change: read it                                                                                                                                                   |
| API contract           | `go run ./cmd/swisscoverage openapi > ../openapi.json` in `backend/`                   | its diff is the public change: may add, never remove or change                                                                                                                            |
| Schema or import       | [migrate and ingest](#database-and-api)                                                | one line per snapshot, then per workbook; run again: `Nothing to load`, for both                                                                                                          |
| Boundaries             | [take a new edition](docs/data-sources.md#municipal-and-cantonal-boundaries-swisstopo) | the edition and `2111 territories` from `pack.ts`, then the same from `migrate`; the cantons and `outside` add up to the snapshot's sites                                                 |
| API                    | [serve](#database-and-api)                                                             | each endpoint answers 200                                                                                                                                                                 |
| Website                | [bun run dev](#website)                                                                | see below                                                                                                                                                                                 |
| Images                 | [compose `app` profile](#images)                                                       | same answers as above, from the images                                                                                                                                                    |
| Releases               | [release-please dry run](#releases)                                                    | `Would open 1 pull requests`                                                                                                                                                              |
| Helm charts            | [kind](#helm-charts)                                                                   | `Every check passed.`                                                                                                                                                                     |

#### Parser

```sh
(set -o pipefail; curl -sSf https://data.geo.admin.ch/ch.bakom.standorte-mobilfunkanlagen/standorte-mobilfunkanlagen/standorte-mobilfunkanlagen_2056.json | go run -C backend ./cmd/swisscoverage parse -)
(set -o pipefail; curl -sSfL https://github.com/mathieumaf/swisscoverage-data/releases/download/antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx | go run -C backend ./cmd/swisscoverage parse -)
```

The second also works with `antenna-database_sunrise_2026-09-02.xlsx`
(`60525 cells, 0 warnings`), and, in `antenna-database-2026-12-11`, with
`antenna-database_sunrise_2026-10-12.xlsx` and
`antenna-database_salt_2026-10-12.xlsx`. It exits with an error when the
download fails or the file is not the dataset.
Warnings do not change the exit status: **read the first line**.

- **A warning about a label** means the file holds a value the parser does
  not know: add it, with a sample taken from that file.
- **A position far from Switzerland** is not a label: the station is left
  out, and a person checks the file.
- **A column holds values the parser does not read** (such as K or W): OFCOM
  now delivers it. Reading it changes the parser and `docs/data-sources.md`.

#### Database and API

```sh
export DATABASE_URL=postgres://swisscoverage:swisscoverage@127.0.0.1:54320/swisscoverage
go run -C backend ./cmd/swisscoverage migrate
go run -C backend ./cmd/swisscoverage ingest   # downloads each snapshot and antenna file once, from the archive
go run -C backend ./cmd/swisscoverage serve    # Serving the API on http://127.0.0.1:8080/v1/
```

To start from nothing:
`docker compose -f deploy/compose.yaml --profile '*' down -v`, then start it
again. In another terminal:

```sh
curl -sS -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8080/v1/stations   # about 200 5600000
curl -sS http://127.0.0.1:8080/v1/stations.csv | head -2                                       # the columns, then the first station; about 23,000 lines, 7 MB
curl -sS 'http://127.0.0.1:8080/v1/stations/search?lat=46.948&lon=7.4474&radius=300&limit=2'
curl -sS 'http://127.0.0.1:8080/v1/stations/2683328_1247916_Sunrise%20ZE416-1'
curl -sS http://127.0.0.1:8080/v1/stations/counts
curl -sS http://127.0.0.1:8080/v1/stations/counts/history                                      # each snapshot's counts, the oldest first
curl -sS http://127.0.0.1:8080/v1/stations/counts/history.csv | head -2                        # the columns, then 23 Nov 2026: all,22777,1225,6236,21378,17545
curl -sS http://127.0.0.1:8080/v1/stations/counts/cantons                                      # the 26 cantons, then outside: together, the snapshot's sites
curl -sS http://127.0.0.1:8080/v1/stations/counts/cantons.csv | grep -c .                       # 163: the columns, then 6 lines per canton and outside
curl -sS 'http://127.0.0.1:8080/v1/stations/counts/municipalities?canton=BE'
curl -sS http://127.0.0.1:8080/v1/stations/counts/municipalities.csv | grep -c .                # 12673
curl -sS http://127.0.0.1:8080/v1/snapshots
curl -sS 'http://127.0.0.1:8080/v1/changes/counts?from=2026-11-23&to=2026-12-21'               # 277 appeared, 166 disappeared, 2756 moved (122 changed too), 411 changed
curl -sS 'http://127.0.0.1:8080/v1/changes?from=2026-12-18&to=2026-12-21'                      # each site, before and after
curl -sS http://127.0.0.1:8080/v1/cells/files                                                  # each operator's latest file, Salt's included
curl -sS 'http://127.0.0.1:8080/v1/stations/2600640_1199640_Swisscom%20BMAO/cells?limit=2'     # its cells, each with its file, date and row
curl -sS 'http://127.0.0.1:8080/v1/cells/search?lat=46.948&lon=7.4474&radius=300&band=3600&limit=2'
curl -sS http://127.0.0.1:8080/v1/cells/counts.csv | cut -d, -f1,6-10                          # swisscom,116412,0,0,73804,42608; sunrise,60454,0,231,44012,16211; salt,72362,0,10843,38083,23436
curl -sS --compressed http://127.0.0.1:8080/v1/cells.csv | wc -lc                              # 249229 131649363 with the snapshot of 23 Dec 2026: the columns, then every cell; the first request takes about 5 s
curl -sS -o /dev/null -w '%{http_code} %{size_download} %{content_type}\n' http://127.0.0.1:8080/v1/cells/tiles/14/8530/5767   # 200 7259 application/vnd.mapbox-vector-tile
curl -sS http://127.0.0.1:8080/livez    # ok
curl -sS http://127.0.0.1:8080/readyz   # ok, or 503 when the database is down
```

A wrong or unknown parameter answers 422, as does a tile outside zooms 6 to
14 or its grid, and changes from a day before the first snapshot. `serve`
only reads: its connections refuse every write. Before `ingest` loads an
antenna file, the cells' answers are empty lists, with every operator's file `null`,
the tiles are empty, and `cells.csv` holds a line per operator without a file.

#### Website

With the API running, in `web/`: `bun run dev` serves
`http://127.0.0.1:4321/` against `http://127.0.0.1:8080`. To stop it if Astro
started it in the background: `bunx --bun astro dev stop`.

- `SWISSCOVERAGE_API_URL`: the API origin browsers call.
- `SWISSCOVERAGE_SERVER_API_URL`: the origin the site's server calls instead,
  when set (in a cluster, the API's internal address).

```sh
curl -sS -o /dev/null -w '%{http_code} %{redirect_url}\n' -H 'Accept-Language: de-CH' http://127.0.0.1:4321/   # 302 http://127.0.0.1:4321/de/
curl -sS http://127.0.0.1:4321/fr/ | grep -o 'id="snapshot"[^<]*'                                                # number of sites and latest snapshot
curl -sS 'http://127.0.0.1:4321/fr/stations/2683328_1247916_Sunrise%20ZE416-1' | grep -o '<h1[^>]*>[^<]*'        # the station's title
curl -sS 'http://127.0.0.1:4321/fr/stations/2600640_1199640_Swisscom%20BMAO' | grep -o 'Selon le fichier[^<]*'      # its cells' file, state and day received
curl -sS 'http://127.0.0.1:4321/fr/stations/2658357_1255984_Salt%20AG_0001A' | grep -o 'Selon le fichier[^<]*'      # Salt's file, from 11 Dec 2026
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:4321/fr/stations/1_2_Nothing                         # 404
curl -sS 'http://127.0.0.1:4321/fr/changes?from=2026-11-23&to=2026-12-21' | grep -o 'Les données publiées le[^<]*' # 23 novembre 2026, comparées à celles publiées le 21 décembre 2026
curl -sS http://127.0.0.1:4321/en/statistics | grep -o 'id="summary"[^<]*'                                       # the latest number of sites, and the change since 23 November 2026
curl -sS http://127.0.0.1:4321/fr/api | grep -o 'curl -sS[^<]*' | head -1 | sed "s/&#39;/'/g; s/&amp;/\&/g"   # a request that runs
```

`/livez` answers `ok`. In a browser, `http://127.0.0.1:4321/fr/` shows the
map: it loads every station from the API and the base map from OpenFreeMap. A
click opens a station's sheet, which links to the station's page. The sheet
shows a rose of the station's directions and its cells by technology,
frequency and band first; a click on a direction, on the rose or on the map,
lists only its cells and makes it stand out on the map, where the other
stations' sectors fade. A station of an operator without a file says so.
That page
shows the station's cells by technology and band, each with where it points,
and says whose antenna files are in and whose are missing; when only the
cells fail, it still answers 200 and says so. The search
finds a label, or an address through swisstopo after three characters:
`Bundesplatz 3 Bern` moves the map to that building. The address keeps the
filters, the open station and the map's position:
`/fr/?operator=swisscom&technology=5G` opens with only Swisscom's 5G sites.
Up to zoom 8 the map groups the stations and asks for no tile of cells; the
legend says to zoom in. From zoom 9 it draws the cells under the stations,
from the API's tiles: below zoom 12 a circle per place, the larger the more
cells; from zoom 12 a
sector per direction of a station, in its operator's colour, a dot for cells
without an azimuth. Cells no public site has are hollow (white inside, near
black in the dark theme), at
every zoom that shows cells: around Zürich main station at zoom 16
(`/en/#map=16/47.3779/8.5396`). The legend, a button under the controls (on
a phone, above them, at the bottom right), gives each operator's file in a few words
(`Salt 12 Oct 2026`) and unfolds to name each file
with its date, and the map's credits gain the antenna database's while
cells show. On a phone they unfold when the map opens and fold behind an
"i" button at the first pan, zoom or click, or after five seconds.
On a phone (up to 640 pixels wide) the map keeps the screen: a bar at the top
holds the search, whose results cover the screen, and a menu with the date of
the data, the operators, the pages, the languages and the theme. A tap on a
station opens its sheet at rest, about 170 pixels high, and moves the map when
the sheet would cover the station; a drag or a tap on its handle pulls it up.
`/fr/?operator=swisscom&band=3600&technology=5G` keeps Swisscom's 5G cells in
3600 MHz; from zoom 9 to 11 the legend says that filter is not exact.
`/en/?kind=outdoor,outdoor_low_power#map=15.83/46.995793/6.944254` draws no
sector without its station's point, nor hollow ones; from zoom 9 to 11 the
legend says the places do not follow the type and power class filters. With the
API stopped once the map is up, moving it at zoom 9 or more says the cells
cannot be loaded, and the stations stay.
The pill's theme button offers System, Light and Dark: the page and the
map's base map change at once, without losing the view, and the choice
stays after a reload. In the dark theme, at zoom 8, the lakes, borders and
names show under the stations' groups.
`/fr/changes` shows what changed over the last 30 days: the totals per kind
of change, which show without JavaScript for every operator together, then a
map and the list of the sites in view. From 23 November to 21 December 2026
(`/fr/changes?from=2026-11-23&to=2026-12-21`): 277 appeared, 166 disappeared,
533 changed, 2,634 only moved. The last are hidden until their total is
clicked, like any other kind. An operator's button keeps or hides its sites,
and the totals follow. A site chosen in the list or on the map shows its
values before and after, ringed on the map; "Voir sur la carte" zooms in on
it. The address keeps the period, the filters and the position:
`/en/changes?change=appeared&operator=salt`. A day outside the archive becomes
its nearest. On a phone the map stands between the totals and the list. With
the API stopped, the page answers 200 and says the data cannot be loaded.
`/fr/statistics` opens with the cells of Swisscom, Sunrise and Salt, a bar each,
divided by technology, from their latest files: 249'228 in all. When only they
fail, the charts still show. Then come the number of sites per operator and per technology,
as two charts of the difference since 23 November 2026. The numbers above a
chart are the latest day's, then those of the day under the pointer, a finger
or the arrow keys. Each chart has buttons that limit it, kept in the address:
`/en/statistics?technology=5G&operator=salt`. The numbers, the lines and the table
show without JavaScript, and "Télécharger" saves
`swisscoverage-cell-counts.csv` under the cells, `swisscoverage-station-counts.csv`
under a chart. Under the charts, "Sites par canton" lists the 26 cantons, the
most sites first, then those outside Switzerland; buttons keep one operator,
one technology, or both, as in the charts. A canton chosen shows its
municipalities (`/fr/statistics?canton=BE`). Two files hold them all,
`swisscoverage-canton-counts.csv` and `swisscoverage-municipality-counts.csv`.
The page ends with every site of the latest snapshot as a file,
`swisscoverage-stations.csv`, then every cell of the latest antenna files,
`swisscoverage-cells.csv`. With the API stopped, the page answers 200
and says the data cannot be loaded. Under 960 pixels wide, the pages of the
navigation fold into a menu.
The last request above prints the API page's first example: run it, and the
API answers the stations around a point. With the API
stopped, the page still answers 200 and says the data cannot be loaded.
`bun run build` then `bun run preview` serves the production build the same
way.

#### Images

Stop `serve` and `bun run dev` first: the containers use the same ports.

```sh
docker compose -f deploy/compose.yaml --profile app up -d --build --wait --remove-orphans
docker compose -f deploy/compose.yaml run --rm ingest
```

The first applies the migrations, then serves the API and the website on the
same addresses as above. Each program connects with its own role: the
migrations as owner, the import as `swisscoverage_ingest` (adds and ends
periods only), the API as `swisscoverage_api` (reads only).
`deploy/local-roles.sql` gives them local passwords. The website's server
reaches the API at `http://api:8080`, browsers at `http://127.0.0.1:8080`.
Ports are published on `127.0.0.1` only.
`docker compose -f deploy/compose.yaml --profile app stop` stops them, each
with status 0. `docker run --rm swisscoverage-backend:local openapi` prints
the contract, as `openapi.json` holds it. CI
runs the same in the `images` job.

Images reach the registry from CI only: the `publish` job of
`.github/workflows/ci.yml`, on `main`, after every check, tagged with the
commit (and the version, for a release).

#### Releases

release-please, in the `release` job, on `main` after `publish`
([decision 39](docs/decisions.md)), keeps a pull request open:
`chore: release X.Y.Z`, with `CHANGELOG.md` and the charts' versions. GitHub
runs its checks only once someone with write access selects "Approve
workflows to run": the maintainer does, before merging it. Merging it is the
release: `publish` tags the images
`X.Y.Z`, then `release` tags `vX.Y.Z` and publishes it. If that run fails,
re-running it makes the release, and release-please opens no other release
pull request meanwhile. A release deploys nothing. To preview,
against a pushed branch:

```sh
bunx release-please@17.6.0 release-pr --dry-run --repo-url mathieumaf/swisscoverage --target-branch <branch> --token "$(gh auth token)"
```

#### Helm charts

A throwaway cluster in Docker, with kind 0.33, Helm 4, kubectl and about 4 GB
of memory for Docker. From the root:

```sh
deploy/kind/up.sh      # its migrations log: The schema is now at version 7.  Loaded the boundaries 2027-01: 2111 territories.  (again: The schema is up to date (version 7).)
deploy/kind/check.sh   # one ok: line per check, then: Every check passed.
kind delete cluster --name swisscoverage
```

`up.sh` creates the cluster `swisscoverage`, the operators of
`deploy/operators.sh`, a CA, an object store, an archive made of the
`testdata` sample, role secrets, and both releases with this working tree's
images, on `swisscoverage.test`, `api.swisscoverage.test` and
`www.swisscoverage.test`. `check.sh` checks two instances, the schema and
PostGIS; each role logging in over TLS and refused what it may not do; a
connection without TLS refused; the import loading the archive once; the
website and the API through the Gateway over HTTPS, with the redirects and
without the API's probes; the check of "Import is current" against the
throwaway archive; the network policies; a base backup and the
archived WAL, and a restore with what was written after the backup; a
primary replaced once deleted, after which the API still answers; and a
deploy with `deploy/cluster/deploy.sh`, API first, then a return to the
earlier images, website first. It
reaches the Gateway through `kubectl port-forward`, on `127.0.0.1` only. CI
runs both in the `charts` job: on `main` always, before `publish`, and on a
pull request that changes what only this job tries, by the list in `ci.yml`.

### The public cluster

Infomaniak, set up from `deploy/cluster` (see its `README.md`). Its kubeconfig
has full admin rights. It stays on the maintainer's machine, in
`~/.kube/swisscoverage-infomaniak.yaml`, context `infomaniak-swisscoverage`,
and **never** enters the repository, a command line, a log or a message.

A command runs against that context **only when the maintainer approved that
command, or its script, in the current task, and the throwaway cluster ran it
first**. Then:

- **Reading is allowed:** `get`, `describe`, `logs`, `events`, `auth can-i`,
  `helm status`, `helm history`, for anything but Secrets.
- **Changing goes only through:** `deploy/cluster/setup.sh`; `helm upgrade` of
  the release `database` with `deploy/cluster/database.yaml` and the
  maintainer's access; `deploy/cluster/deploy.sh`, or
  `HELM_DRIVER=configmap helm upgrade` of the release `swisscoverage` with
  GitHub's access (written by `deploy/cluster/github-kubeconfig.sh` to a file
  only its owner reads, deleted once done); or the workflow Deploy.

The workflow Deploy (`.github/workflows/deploy.yml`) deploys a commit of
`main` once the maintainer approves it in the environment `production`.
`gh workflow run deploy.yml` is a deployment to production: **only when the
maintainer asked for it in the current task**.

`deploy/cluster/check-import.sh <origin>` only reads. Against
`http://127.0.0.1:8080` it prints what the local API serves; against
`https://api.swisscoverage.ch` it is the workflow "Import is current", which
runs it every hour. It prints a line for the snapshot, then one per operator:
`swisscom: the API serves antenna-database_swisscom_2026-10-12.xlsx (…), the latest file the archive held at the import of …`,
the same for Sunrise and Salt. Each `FAIL:` line names the snapshot, or the
operator and the file, that is missing, and it exits 1. With `--archive <directory>`, it reads the
indexes from a copy of the archive's repository instead of GitHub: a copy
with a changed SHA-256 must fail, naming that file.

### What is safe

Everything above, except the public cluster's commands: downloads are public
and read-only; writes go to the working tree, the local database, Docker, or
the throwaway cluster (context `kind-swisscoverage`); everything listens on
`127.0.0.1`. The repository holds no credentials beyond those of the local
database and the throwaway cluster.

### Off limits

- **Other data.** Fetching from any map, website or app not listed in
  `docs/data-sources.md`, even for a fixture or a comparison.
- **Loops on sources.** Downloading OFCOM's file, or swisstopo's boundaries, in
  a loop or in tests (tests read `testdata/` and the boundaries in the program;
  import tests serve their own archive). Calling swisstopo's
  search from a script, a loop or a test (40 requests a minute; website tests
  use written answers).
- **Another database.** Setting `DATABASE_URL` or
  `SWISSCOVERAGE_TEST_DATABASE_URL` to anything but the local database of
  `deploy/compose.yaml`.
- **Listening publicly.** Running `serve`, the website or an image on any
  address other machines can reach, outside a deployment: such as
  `serve -listen :8080`, `astro dev --host`, `HOST=0.0.0.0` for the production
  build, or a container port published on anything but `127.0.0.1`
  (`docker run -p 8080:8080`).
- **Pushing images** to `ghcr.io` or any registry by hand.
- **Releasing by hand.** Creating a `v*` tag or a GitHub release, editing
  `CHANGELOG.md`, `.release-please-manifest.json` or the charts' versions
  outside the release pull request, or running release-please without
  `--dry-run`.
- **Another API.** Setting `SWISSCOVERAGE_API_URL` or
  `SWISSCOVERAGE_SERVER_API_URL` to an API you do not run yourself.
- **Another cluster.** Running `deploy/operators.sh`,
  `deploy/cluster/setup.sh`, `helm` or `kubectl` against any cluster but
  `kind-swisscoverage` and, as above, `infomaniak-swisscoverage`.
- **On the public cluster, even approved:** reading or printing a Secret
  (except through `setup.sh` and `github-kubeconfig.sh`); keeping a kubeconfig
  or token anywhere but a file only its owner reads, deleted once done, or the
  secret `KUBECONFIG` of `production` as `deploy/cluster/README.md` says;
  `helm uninstall`; `helm rollback` of `database`; deleting the namespace, the
  `Cluster`, a volume or a backup; creating resources outside
  `deploy/cluster` and the charts.
- **The production gate.** Approving or rejecting a deployment waiting in
  `production` (in GitHub's pages or through `pending_deployments`), or
  changing that environment's reviewers, branches or secrets except as
  `deploy/cluster/README.md` says. The maintainer's approval is what keeps a
  deployment from running unattended.

A pull request that adds a deployment extends this section: how to run it
against throwaway data, and which commands touch production and are off
limits.

## Code Review Rules

Flag a change when:

- **It loses what the source said.** One unknown label drops a station or
  fails the parser, so a new upstream value blocks the daily import. Expected:
  keep the station and what is recognised, set the rest to `unknown`, `nil` or
  an empty list, and warn.
- **It invents meaning.** The parser guesses what the file does not state (an
  operator for a bare code, a technology, a default power class), or treats a
  station label as unique. Label plus position is the smallest safe identity.
- **It loses or misplaces a site's canton.** The cantons and "outside" no longer
  add up to the snapshot's sites, or `boundaries.ndjson.gz` changes without its
  edition and SHA-256 in `docs/data-sources.md`, or by anything but `pack.ts`.
- **It misplaces sites.** Coordinates read without checking EPSG:2056, east and
  north swapped, or LV95 converted by approximate formulas instead of PostGIS.
- **It brings in data we may not use.** A fixture or file not from a source in
  `docs/data-sources.md`, anything scraped, or a dropped attribution: OFCOM;
  OpenFreeMap, OpenMapTiles and OpenStreetMap for the base map; swisstopo for
  the search and the boundaries.
- **It breaks the parser's boundary.** `backend/internal/ofcom` reads the
  network, files, the environment, a database or the clock. Reading files is
  the job of the command and the tests.
- **It opens a second path to the data.** The website or the MCP server
  imports backend code or connects to the database instead of calling the
  public API.
- **It breaks the schema's promises.** A merged migration is edited; a new one
  removes, renames or tightens what the previous program relies on (two
  versions run side by side during an update and after a rollback); a new
  table or view lacks grants for the import's and the API's roles; the API
  gets more than reading, or the import more than adding rows and ending
  periods.
- **It rewrites history.** The import changes a recorded period other than by
  ending it, loads a snapshot out of order, or writes one in more than one
  transaction.
- **It trusts the archive.** An index value used before it is checked, a file
  parsed before its checksum is verified, or a download without a bound.
- **It builds SQL from strings.** Queries live in
  `backend/internal/store/queries.sql`, with parameters.
- **It breaks the API's promises.** `openapi.json` loses, renames or changes
  the meaning of something it describes; a response with data loses OFCOM's
  attribution; a list loses its size bound; a parameter goes unvalidated; an
  error shows internals; an error is sent with a header that lets it be
  cached.
- **It lets the API write.** The API reads through `store.OpenReadOnly` and
  read-only transactions only, as `swisscoverage_api`.
- **It trusts what the website receives.** A page renders a string from the
  API or the request as HTML (`set:html`, `dangerouslySetInnerHTML`); an API
  call's address is built from anything but `SWISSCOVERAGE_API_URL`,
  `SWISSCOVERAGE_SERVER_API_URL` and the contract's paths; a browser is sent
  the origin of `SWISSCOVERAGE_SERVER_API_URL`; a visitor sees an error's
  details.
- **It loosens an image.** A base image without its digest; a final image that
  runs as root or carries a shell, a compiler or tools it does not need; a
  build with another Go or Bun than the repository's; a `.dockerignore` that
  lets in history, local data or `.env` files. A job other than `publish` gets
  `packages: write`, or `publish` runs on anything but `main` after `check`. A
  job other than `release` gets `contents: write` or `pull-requests: write`,
  `release` runs on anything but `main` after `publish`, or a run releases
  another commit than its own.
- **It loosens the deployment.**
  - A chart writes a password into a manifest, a value or a release instead
    of naming a secret created in the cluster.
  - A program connects without TLS or without `sslmode=verify-full`, or
    `pg_hba` accepts a connection without TLS.
  - A container runs as root, may gain privileges, writes to its root file
    system, or keeps a service account token it does not need.
  - The `Cluster` or its `ObjectStore` loses `helm.sh/resource-policy: keep`,
    backups stop archiving the WAL, or migrations stop running before the
    programs of an upgrade.
  - A route publishes more than the website and the API's `/v1` (such as the
    probes), or serves a public hostname over HTTP instead of redirecting.
  - A network policy lets anything but the API, the import and the migrations
    reach the database, or a program reach more than it needs, or a program is
    left without one.
  - An operator's manifest is applied without its checksum, or a command of
    `deploy/kind` acts on another context than `kind-swisscoverage`.
  - The workflow Deploy runs without the environment `production`, from
    another branch than `main`, on another event than `workflow_dispatch`,
    deploys an image by tag rather than digest, or exposes the secret
    `KUBECONFIG` to a step other than the one that deploys, to an action or
    to a log; or another
    workflow or job names that environment.

What to review, and how:

- Skip `LICENSE` and `CODE_OF_CONDUCT.md`.
- Samples under `**/testdata/` and `**/fixtures/`: check where they come
  from, not their formatting.
- A `*.golden.json` change is a change to the parser's behaviour.
- Review `bun.lock` and `backend/go.sum`: they pick the versions that run.
- `openapi.json` is generated: review it as the public contract change it
  shows, and check it changed only with `backend/internal/api` or the
  parser's vocabularies. `web/src/api/schema.ts` changes only with
  `openapi.json`.
- `backend/internal/store/query/` is generated: review `queries.sql` and the
  migrations, and check it changed only with them.
- `CHANGELOG.md` and `.release-please-manifest.json` change only in
  release-please's pull request, with the charts' versions. Review that pull
  request's version and changelog against the commits since the last release.

Cite file:line for every finding, and post at most 3 nits.

## Risk

When paths overlap, the higher tier wins.

**High**

- `.github/workflows/**`, `.github/dependabot.yml`: what runs with the
  repository's token, and what may merge.
- `release-please-config.json`, `.release-please-manifest.json`,
  `CHANGELOG.md`: what a release is, and its version.
- `backend/go.mod`, `backend/go.sum`, `package.json`, `bun.lock`,
  `web/package.json`, `web/bun.lock`: the toolchains and dependencies that run.
- `AGENTS.md`, `CLAUDE.md`, `SECURITY.md`, `docs/security/**`: they steer
  review and shipping.
- `docs/data-sources.md`: adding a source there is what allows its data in.
- `LICENSE`: the terms of the whole project.
- `backend/internal/boundaries/**`: which canton every site is in.
- `backend/internal/store/**`: the schema, its migrations, every query that
  writes.
- `openapi.json`, `backend/internal/api/**`: the public contract, and what
  answers the internet.
- `deploy/**`, any `Dockerfile` and `.dockerignore`: what runs, what goes into
  an image, and how it is released and deployed.

**Medium**

- Everything not listed in High or Low, such as the other Go files under
  `backend/`, `web/src/`, `web/astro.config.ts` and `biome.json`.
- `docs/architecture.md`, `docs/decisions.md`: a wrong statement misdirects
  real work.
- `**/testdata/**`, `**/fixtures/**`: data entering the repository, and the
  parser's behaviour written down.

**Low**

- `README.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, and other `docs/**`.
- `.github/ISSUE_TEMPLATE/**`, `.github/PULL_REQUEST_TEMPLATE.md`.
- `**/*_test.go`, `**/*.test.ts`.
