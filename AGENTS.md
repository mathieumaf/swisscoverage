# swisscoverage

An open map, API and MCP server for mobile network antennas in Switzerland,
built on OFCOM's open data. The project is at its beginning. Today the code is
the backend, in Go under `backend/`: the `swisscoverage` program with five
commands, `serve`, `openapi`, `parse`, `migrate` and `ingest`; the parser for
OFCOM's file; the database, PostgreSQL with PostGIS, with the import that
loads the archive into it; and the public, read-only API, with its contract
in `openapi.json`. The website, in TypeScript with Astro under `web/`, is
started: its pages are rendered on a server that calls the API, its home
page is the map of every station, and each station has a page with its
history. The backend and the website each ship in an image,
`backend/Dockerfile` and `web/Dockerfile`, which CI publishes from `main`.
The Helm charts of `deploy/charts` run the database with CloudNativePG, and
the programs: the migrations before each upgrade, the API, the website, the
daily import, their routes through the Gateway API and their network
policies; CI installs them in a throwaway cluster, and the public cluster,
at Infomaniak, runs them, set up from `deploy/cluster`, and deployed by the
workflow Deploy once the maintainer approves.
The MCP server is planned.

- `docs/architecture.md`: read before adding a module, a command or a
  dependency. It says what exists, what is planned, and where a change belongs.
- `docs/decisions.md`: read before proposing another language, framework or
  service. It says why each choice was made and what would reopen it.
- `docs/roadmap.md`: the order of work, and what "done" means for each step.
- `docs/data-sources.md`: read before touching a parser or adding data. It
  describes each source file and the rule on which data may be used.

Everything in the repository and on GitHub is written in English.

## Proof

Run with the Go version of `backend/go.mod`, Bun 1.4.5 and Docker. The change
is good when each command exits 0 and prints what is expected.

Start the local database first. It is the one of `deploy/compose.yaml`, and
it holds nothing that cannot be loaded again:

```sh
docker compose -f deploy/compose.yaml up -d --wait
```

| Command                 | Run in     | Proves                                                                        | Expected                     |
| ----------------------- | ---------- | ----------------------------------------------------------------------------- | ---------------------------- |
| `CI=true go test ./...` | `backend/` | the tests, those on the database included, and that `openapi.json` is current | prints `ok` for each package |
| `go vet ./...`          | `backend/` | no suspicious construct                                                       | prints nothing               |
| `gofmt -l .`            | `backend/` | formatting of the Go code                                                     | prints nothing               |
| `go mod tidy -diff`     | `backend/` | `go.mod` and `go.sum` match the imports                                       | prints nothing               |
| `go generate ./...`     | `backend/` | the generated query code is current                                           | `git status` shows no change |
| `bun run check`         | the root   | lint and formatting of Markdown, JSON, YAML and TypeScript                    | prints `No fixes applied.`   |
| `bun run generate`      | `web/`     | the website's types match `openapi.json`                                      | `git status` shows no change |
| `bun run check`         | `web/`     | the type checks of the website, `.astro` files included                       | prints `0 errors`            |
| `bun test`              | `web/`     | the website's tests                                                           | prints `0 fail`              |
| `bun run build`         | `web/`     | the website builds for production                                             | prints `Complete!`           |

Run `bun install --frozen-lockfile` at the root and in `web/` first.

Without `CI=true`, the tests that need the database are skipped when it does
not answer, and `go test` still prints `ok`: that proves nothing about the
database. With it, they fail instead. Each test gets a database of its own,
created beside the local one and dropped when the test ends.

`gofmt -l .` exits 0 even when it lists files: read its output. `gofmt -w .`
fixes the Go formatting and `bun run format` fixes the rest.

To see a parser change against real data, parse today's public file:

```sh
(set -o pipefail; curl -sSf https://data.geo.admin.ch/ch.bakom.standorte-mobilfunkanlagen/standorte-mobilfunkanlagen/standorte-mobilfunkanlagen_2056.json | go run -C backend ./cmd/swisscoverage parse -)
```

It prints about `23000 stations, 0 warnings`, then the counts per operator,
kind and technology, and exits 0. It exits with an error when the download
fails or the file is not the dataset. Warnings do not change the exit status:
read the first line. A warning means the file contains a label the parser does
not know: add it, with a sample taken from that file. A warning that a position
is far from Switzerland is not a label: the station is left out, and a person
checks the file.

To see a parser change against a delivery of OFCOM's antenna database, parse
a workbook of the archive:

```sh
(set -o pipefail; curl -sSfL https://github.com/mathieumaf/swisscoverage-data/releases/download/antenna-database-2026-12-04/antenna-database_swisscom_2026-10-12.xlsx | go run -C backend ./cmd/swisscoverage parse -)
```

It prints `116412 cells, 0 warnings`, then the counts per operator,
technology, band and kind, and the rows that repeat a cell. Sunrise's,
`antenna-database_sunrise_2026-09-02.xlsx`, prints `60525 cells, 0 warnings`.
A warning about a value means the same as for the public file. A warning
that a column holds values the parser does not read, such as K or W, means
OFCOM now delivers that column: reading it is a change to the parser and to
`docs/data-sources.md`.

To show that a parser change alters nothing else, save that file once, run
`swisscoverage parse -json <file>` before and after the change, and compare the
two outputs.

`go test ./internal/ofcom -update`, run in `backend/`, rewrites the golden
files from what the parsers return. Its diff is then part of the change: read
it.

`openapi.json`, at the root, is the API's contract as
`swisscoverage openapi` prints it, and a test fails when the two differ. After
a change to the API, `go run ./cmd/swisscoverage openapi > ../openapi.json`,
run in `backend/`, writes it again. Its diff is the change to the public
contract: read it. It may add, never remove or change what exists.

To see a change to the schema or to the import against real data, load the
archive into the local database:

```sh
export DATABASE_URL=postgres://swisscoverage:swisscoverage@127.0.0.1:54320/swisscoverage
go run -C backend ./cmd/swisscoverage migrate
go run -C backend ./cmd/swisscoverage ingest
```

`ingest` prints one line per snapshot it loads, with the sites that appeared,
disappeared and changed, and exits 0. Run it again: it prints
`Nothing to load` and changes nothing. It downloads each snapshot once, from
the project's own archive. To start from nothing, throw the database away
with `docker compose -f deploy/compose.yaml --profile '*' down -v`, which
also removes the containers of the images below, and start it again.

To see a change to the API against real data, load the archive as above,
then serve it with the same `DATABASE_URL`:

```sh
go run -C backend ./cmd/swisscoverage serve
```

It prints `Serving the API on http://127.0.0.1:8080/v1/` and answers until it
is interrupted. In another terminal, each endpoint answers 200:

```sh
curl -sS -o /dev/null -w '%{http_code} %{size_download}\n' http://127.0.0.1:8080/v1/stations
curl -sS 'http://127.0.0.1:8080/v1/stations/search?lat=46.948&lon=7.4474&radius=300&limit=2'
curl -sS 'http://127.0.0.1:8080/v1/stations/2683328_1247916_Sunrise%20ZE416-1'
curl -sS http://127.0.0.1:8080/v1/stations/counts
curl -sS http://127.0.0.1:8080/v1/snapshots
```

The first prints about `200 5600000`: every station, as GeoJSON. A search
names a station's `id`, which reads it back once percent-encoded. A request
with a parameter that is wrong or unknown answers 422. `serve` only reads:
its connections refuse every write. Its probes, outside `/v1` and outside the
contract, answer `ok`: `curl -sS http://127.0.0.1:8080/livez` while it runs,
and `curl -sS http://127.0.0.1:8080/readyz` while the database answers too,
or 503 when it does not.

To see a change to the website, serve the API as above, then, in `web/`:

```sh
bun run dev
```

It serves the site on `http://127.0.0.1:4321/`, against the API at
`http://127.0.0.1:8080`; `SWISSCOVERAGE_API_URL` names another origin, such
as `http://127.0.0.1:8081`. That origin is the one browsers call; the site's
own server calls `SWISSCOVERAGE_SERVER_API_URL` instead when it is set, as a
cluster gives it the API's address inside the cluster. `/livez` answers `ok`
while the site's server runs. Astro may start it in the background and print
how to stop it, `bunx --bun astro dev stop`. In another terminal:

```sh
curl -sS -o /dev/null -w '%{http_code} %{redirect_url}\n' -H 'Accept-Language: de-CH' http://127.0.0.1:4321/
curl -sS http://127.0.0.1:4321/fr/ | grep -o 'id="snapshot"[^<]*'
curl -sS 'http://127.0.0.1:4321/fr/stations/2683328_1247916_Sunrise%20ZE416-1' | grep -o '<h1[^>]*>[^<]*'
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:4321/fr/stations/1_2_Nothing
curl -sS http://127.0.0.1:4321/fr/api | grep -o 'curl -sS[^<]*' | head -1 | sed "s/&#39;/'/g; s/&amp;/\&/g"
```

The first prints `302 http://127.0.0.1:4321/de/`: the root sends each visitor
to their language. The second prints the number of sites and the date of the
latest snapshot. The third prints the title of a station's page, which the
server renders with what OFCOM publishes of it and its history; the fourth
prints `404`, for a station the API does not know. The fifth prints the
first request of the page about the API, which the page generates from
`openapi.json`: run it, and the API answers the stations around a point. Open `http://127.0.0.1:4321/fr/` in a browser to see the
map: the browser itself loads every station from the API, at the origin of
`SWISSCOVERAGE_API_URL`, and the base map from OpenFreeMap. A click on a
station opens its sheet, which links to the station's page. The panel filters the stations, and its search
finds a station by its label, or an address, a postcode or a municipality
through swisstopo's location search, which the browser calls once three
characters are typed: `Bundesplatz 3 Bern` moves the map to that building.
The address keeps the filters, the open station and the map's position, so
`http://127.0.0.1:4321/fr/?operator=swisscom&technology=5G` opens with only
Swisscom's 5G sites. With the API stopped, the page still
answers 200 and says the data cannot be loaded. `bun run build` then `bun run preview` serves the
production build the same way.

To see a change to an image, or the program and the website as they will be
deployed, build the images and run them against the local database, from the
root. Stop `serve` and `bun run dev` first: the containers take the same
ports.

```sh
docker compose -f deploy/compose.yaml --profile app up -d --build --wait --remove-orphans
docker compose -f deploy/compose.yaml run --rm ingest
```

The first applies the migrations, then serves the API and the website from
their images, on `http://127.0.0.1:8080/v1/` and `http://127.0.0.1:4321/`:
the requests above answer the same. It also removes the containers of
services the file no longer has, such as a `net` that held these ports
before. The second runs `ingest` from the image,
and prints what it prints above. Each program connects with its own role: the
migrations as the owner of the schema, the import as `swisscoverage_ingest`,
which adds and ends periods and changes nothing else, and the API as
`swisscoverage_api`, which only reads. The migrations create both roles, and
`deploy/local-roles.sql` lets them log in, with local passwords. The
website's server reaches the API at `http://api:8080`, and browsers at
`http://127.0.0.1:8080`. The containers listen on every interface of their
own network, and Compose publishes their ports on `127.0.0.1` only.
`docker compose -f deploy/compose.yaml --profile app stop` stops them, and
each exits with status 0, as Kubernetes expects of a container it asks to
stop. `docker run --rm swisscoverage-backend:local openapi` prints the
contract, as `openapi.json` holds it. CI runs the same, against an empty
database, in the `images` job.

The images reach the registry from CI only: on `main`, once every check has
passed, the `publish` job of `.github/workflows/ci.yml` pushes them to
`ghcr.io`, tagged with the commit they were built from, and, for the commit
of a release, with its version too.

Releases are prepared by release-please, in the `release` job of the same
workflow, which runs on `main` after `publish` (decision 39). It keeps a
pull request open, `chore: release X.Y.Z`, with `CHANGELOG.md`, drawn from
the titles of the commits since the last release, and the version in both
charts. GitHub runs the checks of what that job pushes only once someone
with write access selects "Approve workflows to run" on the pull request:
the maintainer does before merging it. Merging it is the release: in the
run of that commit, `publish` tags its images `X.Y.Z`, then `release` tags
the commit `vX.Y.Z` and publishes the release on GitHub. When that run
fails, running it again makes the release: no other run does, and
release-please opens no other release pull request meanwhile. A release
deploys nothing.
To see what release-please would propose, without writing anything, run
its command line, at the version the action bundles, in dry run against a
pushed branch:

```sh
bunx release-please@17.6.0 release-pr --dry-run --repo-url mathieumaf/swisscoverage --target-branch <branch> --token "$(gh auth token)"
```

It prints `Would open 1 pull requests`, the next version and its changelog.

To see a change to the Helm charts of `deploy/charts`, or to the operators
they need, install them in a throwaway Kubernetes cluster, which kind runs in
Docker on this machine. It needs kind 0.33, Helm 4 and kubectl, and about
4 GB of memory for Docker. From the root:

```sh
deploy/kind/up.sh
deploy/kind/check.sh
```

The first creates the cluster `swisscoverage`, unless it exists, installs
the operators of `deploy/operators.sh`, a `GatewayClass` and a certificate
authority of its own (`deploy/kind/cluster-setup.yaml`), an object store
for the backups, an archive for the import, made of the sample of OFCOM's
file under `backend/internal/ofcom/testdata`, the secrets of the roles,
with random passwords, then the release `database` of
`deploy/charts/database`, and the release `swisscoverage` of
`deploy/charts/swisscoverage` with the two images of this working tree,
under the hostnames `swisscoverage.test`, `api.swisscoverage.test` and
`www.swisscoverage.test`.
It ends with the log of the migrations, which run before that release:
`The schema is now at version 4.` the first time, and
`The schema is up to date (version 4).` when it runs again, which upgrades
both releases. It takes a few minutes the first time. The second prints one
`ok:` line per check, then `Every check passed.`, and exits 0: two
instances, the schema and PostGIS, each role logging in over TLS and
refused what it may not do, a connection without TLS refused, the import
loading the archive once, the website and the API through the Gateway
over HTTPS, with the redirects and without the API's probes, the network
policies, a base backup and the archived write-ahead log, a database
restored from them with what was written after the backup, a primary
replaced once deleted, after which the API still answers, and a
deployment of other images with `deploy/cluster/deploy.sh` and GitHub's
access, the API's first, then a return to the earlier ones, the website's
first, as the workflow Deploy makes them. It reaches the
Gateway through `kubectl port-forward`, on `127.0.0.1` only. It takes a
few minutes. CI runs
both in the `charts` job. `kind delete cluster --name swisscoverage` throws
the cluster away, with everything in it.

The public cluster, at Infomaniak, is set up from `deploy/cluster`, which
its `README.md` describes. Its kubeconfig gives full administrator rights:
it stays on the maintainer's machine, in
`~/.kube/swisscoverage-infomaniak.yaml`, under the context
`infomaniak-swisscoverage`, and never enters the repository, a command
line, a log or a message. A command runs against that context only when
the maintainer has approved that command, or the script it is part of, in
the current task, and the throwaway cluster ran the same first. Then:

- Reading what runs is allowed: `get`, `describe`, `logs`, `events`,
  `auth can-i`, `helm status` and `helm history`, for anything but Secrets.
- Changing it goes through `deploy/cluster/setup.sh`; `helm upgrade` of the
  release `database` with `deploy/cluster/database.yaml`, with the
  maintainer's access; `deploy/cluster/deploy.sh`, or
  `HELM_DRIVER=configmap helm upgrade` of the release `swisscoverage`,
  with GitHub's access, which `deploy/cluster/github-kubeconfig.sh` writes
  to a file only its owner reads, deleted once done; or the workflow
  Deploy.

The workflow Deploy, of `.github/workflows/deploy.yml`, deploys a commit
of `main` to the public cluster, once the maintainer approves the run in
the environment `production`. Against throwaway data, it is
`deploy/cluster/deploy.sh`, which `deploy/kind/up.sh` installs the
programs with, and which `deploy/kind/check.sh` runs forward and back.
Starting it, `gh workflow run deploy.yml`, asks for a deployment of
production: only when the maintainer asked for it in the current task.
`deploy/cluster/check-import.sh <origin>` only reads: the archive's index
and one page of the API at that origin. Against the local API,
`http://127.0.0.1:8080`, loaded as above, it prints what the API serves
and exits 0; against `https://api.swisscoverage.ch`, it is what the
workflow "Import is current" runs.

Everything above is safe: the downloads are public, read-only files, what is
written goes to the working tree, to the local database or to Docker on this
machine, and `serve` listens on this machine only, like the website, whose
server calls the API named by `SWISSCOVERAGE_API_URL`, or by
`SWISSCOVERAGE_SERVER_API_URL`, and nothing else, and
like the images, whose ports are published on `127.0.0.1`, and like the
throwaway cluster, whose API answers on `127.0.0.1` and which every command
of `deploy/kind` names by its context, `kind-swisscoverage`. The repository
holds no credentials beyond the ones of that local database and that
throwaway cluster. Only the commands against the public cluster's context,
above, touch production.

Off limits:

- Fetching data from any map, website or app other than the sources listed in
  `docs/data-sources.md`, including to build a fixture or to compare results.
- Downloading the OFCOM file in a loop or in tests. Tests read `testdata/`,
  and the tests of the import read an archive they serve themselves.
- Calling swisstopo's location search from a script, in a loop or in tests:
  its terms allow 40 requests a minute. The website's tests read answers
  written in the tests.
- Setting `DATABASE_URL` or `SWISSCOVERAGE_TEST_DATABASE_URL` to anything but
  the local database of `deploy/compose.yaml`. `migrate` changes a schema,
  `ingest` writes, `serve` publishes what it reads, and the tests create and
  drop databases on the server they are given.
- Running `serve` on an address other machines can reach, such as
  `-listen :8080`, outside a deployment, and the same for the website:
  `astro dev --host`, or `HOST=0.0.0.0` for the production build, and for
  the images: a port published on anything but `127.0.0.1`, such as
  `docker run -p 8080:8080`.
- Pushing an image to `ghcr.io`, or to any registry, by hand. CI publishes the
  images, from `main` only.
- Creating a tag `v*` or a GitHub release by hand, editing `CHANGELOG.md`,
  `.release-please-manifest.json` or the charts' versions outside the
  release pull request, or running release-please without `--dry-run`. The
  `release` job makes releases, once the maintainer merges its pull request.
- Setting `SWISSCOVERAGE_API_URL` or `SWISSCOVERAGE_SERVER_API_URL` to an API
  you do not run yourself.
- Running `deploy/operators.sh`, `deploy/cluster/setup.sh`, `helm` or
  `kubectl` against any cluster but the throwaway one, `kind-swisscoverage`,
  and the public one, `infomaniak-swisscoverage`, as above. The charts
  change a database and the operators change a whole cluster.
- On the public cluster, even approved: reading or printing a Secret's
  content, other than through `deploy/cluster/setup.sh` and
  `deploy/cluster/github-kubeconfig.sh`; keeping a kubeconfig or a token
  anywhere but a file only its owner reads, deleted once done, or the
  secret `KUBECONFIG` of the environment `production`, as
  `deploy/cluster/README.md` stores it; `helm uninstall`,
  `helm rollback` of the release `database`, deleting the namespace, the
  `Cluster`, a volume or a backup; and creating the cluster's resources
  outside `deploy/cluster` and the charts.
- Approving or rejecting a deployment waiting in the environment
  `production`, in GitHub's pages or through its API
  (`pending_deployments`), and changing that environment's reviewers,
  branches or secrets but as `deploy/cluster/README.md` says: the
  maintainer's approval is what keeps a deployment from running unattended.

When a deployment is added, the pull request that adds it must extend this
section: how to run it against throwaway data, and which commands touch
production and are off limits.

## Code Review Rules

Flag a change when:

- **It loses what the source said.** A parser drops a station, or fails,
  because of one label it does not recognise, so a new upstream value blocks
  the whole daily import. The expected behaviour is to keep the station, keep
  what the parser does recognise, set the rest to `unknown`, `nil` or an empty
  list, and add a warning.
- **It invents meaning.** A parser guesses a value the file does not state:
  an operator for a bare station code, a technology, a default power class. Or
  it treats the station label as unique. One label appears at several
  positions; the pair of label and position is the smallest safe identity.
- **It misplaces sites.** Coordinates are read without checking that the file
  is in EPSG:2056, east and north are swapped, or LV95 is converted with
  approximate formulas instead of being left to PostGIS.
- **It brings in data we may not use.** A fixture or data file that does not
  come from a source documented in `docs/data-sources.md`, anything scraped
  from another map or app, or a change that drops the attribution to OFCOM,
  or the base map's to OpenFreeMap, OpenMapTiles and OpenStreetMap, or the
  search's to swisstopo.
- **It breaks the parser's boundary.** The parser (`backend/internal/ofcom`)
  reads the network, the file system, the environment, a database or the
  clock. It must stay pure so its tests are deterministic. Reading files is
  the job of the command that calls it, and of its tests.
- **It opens a second path to the data.** The website or the MCP server
  imports backend code or connects to the database instead of calling the
  public API. Both are clients of the API, like any third party.
- **It breaks the schema's promises.** A migration that is already merged is
  edited instead of followed by a new one. Or a new migration removes,
  renames or tightens something the previous version of the program relies
  on: two versions run side by side during an update and after a rollback.
  Or a migration adds a table or a view without granting the import's and the
  API's roles what they need of it, or grants the API more than reading, or
  the import more than adding rows and ending periods.
- **It rewrites history.** The import changes a period that is already
  recorded for anything but ending it, loads a snapshot out of order, or
  writes a snapshot in more than one transaction.
- **It trusts the archive.** A value from the archive's index is used before
  it is checked, a file is parsed before its checksum is verified, or a
  download has no bound. The archive is written by an unattended job.
- **It builds SQL from strings.** Queries live in
  `backend/internal/store/queries.sql`, with parameters.
- **It breaks the API's promises.** A change to `openapi.json` removes,
  renames or changes the meaning of something it already describes: clients
  built on the previous contract keep running. Or a response that carries
  data loses OFCOM's attribution, a list loses its bound on size, a parameter
  goes unvalidated, an error shows the server's internals, or an error is
  sent with a header that lets it be cached.
- **It lets the API write.** The API reads through
  `store.OpenReadOnly` and read-only transactions only, as
  `swisscoverage_api`, a role that can only read.
- **It trusts what the website receives.** A page renders a string from the
  API or from the request as HTML (`set:html`, `dangerouslySetInnerHTML`),
  builds the address of an API call from anything but `SWISSCOVERAGE_API_URL`,
  `SWISSCOVERAGE_SERVER_API_URL` and the paths of the contract, sends a
  browser the origin of `SWISSCOVERAGE_SERVER_API_URL`, or shows a visitor the
  details of an error.
- **It loosens an image.** A base image without its digest, a final image
  that runs as root or carries a shell, a compiler or development tools it
  does not need, a build with another Go or Bun than the repository's, or a
  `.dockerignore` that lets the repository's history, local data or `.env`
  files into the build. Or a job other than `publish` gets
  `packages: write`, or `publish` runs on anything but `main` after `check`.
  Or a job other than `release` gets `contents: write` or
  `pull-requests: write`, `release` runs on anything but `main` after
  `publish`, or a run creates a release for another commit than its own.
- **It loosens the deployment.** A chart writes a password into a
  manifest, a value or a release, instead of naming a secret created in the
  cluster. A program connects to the database without TLS or without
  `sslmode=verify-full`, or `pg_hba` accepts a connection without TLS. A
  container runs as root, may gain privileges, writes to its root file
  system, or keeps the service account's token without needing it. The
  `Cluster` or its `ObjectStore` loses `helm.sh/resource-policy: keep`, the
  backups stop archiving the write-ahead log, or the migrations stop
  running before the programs of an upgrade. A route publishes more than
  the website and the API's `/v1`, such as the API's probes, or serves a
  public hostname over HTTP instead of redirecting it. A network policy lets
  anything but the API, the import and the migrations reach the database,
  or a program reach more than it needs, or a program of the chart is left
  without one. Or an operator's manifest is
  applied without its checksum, or a command of `deploy/kind` acts on
  another context than `kind-swisscoverage`. Or the workflow Deploy runs
  without the environment `production`, from another branch than `main`,
  on another event than `workflow_dispatch`, deploys an image by its tag
  rather than its digest, or exposes the secret `KUBECONFIG` to a step
  other than the one that deploys, to an action, or to a log; or another
  workflow or job names that environment.

Skip third-party texts: `LICENSE` and `CODE_OF_CONDUCT.md`. For the samples
under `**/testdata/` and `**/fixtures/`, check where they come from, not their
formatting. A `*.golden.json` file records what the parser returns: review a
change to it as a change to the parser's behaviour. Review `bun.lock` and
`backend/go.sum`: they pick the dependency versions that run. `openapi.json`
is generated: review it as the change to the public contract that it shows,
and check that it changed only with `backend/internal/api` or with the
parser's vocabularies, which it lists. `web/src/api/schema.ts` is generated
from it: check that it changed only with `openapi.json`. The code under
`backend/internal/store/query/` is generated: review `queries.sql` and the
migrations it comes from, and check that it changed only with them.
`CHANGELOG.md` and `.release-please-manifest.json` are written by
release-please: check that they change only in its release pull request,
with the charts' versions, and review that pull request's version and
changelog against the commits since the last release.

Cite file:line for every finding, and post at most 3 nits.

## Risk

When paths overlap, the higher tier wins.

**High**

- `.github/workflows/**`, `.github/dependabot.yml`: what runs with the
  repository's token, and what may merge.
- `release-please-config.json`, `.release-please-manifest.json`,
  `CHANGELOG.md`: what a release is, and its version.
- `backend/go.mod`, `backend/go.sum`, `package.json`, `bun.lock`: the Go
  version and the dependencies that run.
- `AGENTS.md`, `CLAUDE.md`, `SECURITY.md`, `docs/security/**`: they steer
  review and shipping.
- `docs/data-sources.md`: the list of sources the project may use. Adding one
  there is what allows its data in.
- `LICENSE`: the terms of the whole project.
- `backend/internal/store/**`: the schema, its migrations, and every query
  that writes to the database.
- `openapi.json` and `backend/internal/api/**`: the public API's contract, and
  what answers requests from the internet.
- `deploy/**`, any `Dockerfile` and `.dockerignore`: what runs, locally
  today, what goes into an image, and what is released and how.
- `web/package.json`, `web/bun.lock`: the website's dependencies, and what
  runs them.

**Low**

- `README.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, and `docs/**` other
  than the High and Medium paths.
- `.github/ISSUE_TEMPLATE/**`, `.github/PULL_REQUEST_TEMPLATE.md`.
- `**/*_test.go` and `**/*.test.ts`.

**Medium**

- Everything not listed in High or Low: for example the other Go files under
  `backend/`, the website's code under `web/src/`, `web/astro.config.ts`, and
  `biome.json`.
- `docs/architecture.md` and `docs/decisions.md`: agents and contributors act
  on them, so a wrong statement there misdirects real work.
- `**/testdata/**` and `**/fixtures/**`: a sample is data entering the
  repository, so its origin gets a real review, and a golden file is the
  parser's behaviour written down.
