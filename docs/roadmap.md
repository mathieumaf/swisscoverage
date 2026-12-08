# Roadmap

What is done, what comes next, and when a step counts as done. Why each choice
was made is in [decisions.md](decisions.md).

## At a glance

Milestones carry names, not version numbers: release-please numbers each
release from the commits
([decision 39](decisions.md#39-releases-by-release-please-one-version)), and
1.0 is the stable API
([decision 42](decisions.md#42-milestones-have-names-10-is-a-stable-api)).

| When      | Milestone            | Goal                                                              | Steps       |
| --------- | -------------------- | ----------------------------------------------------------------- | ----------- |
| Done      | **Public map**       | OFCOM's public file on a map, behind a public API                 | 1 to 6, 10  |
| Done      | **Antenna files**    | OFCOM's antenna database documented, archived and parsed          | 11 to 13    |
| **Now**   | **Cells**            | Cells and bands from the files OFCOM sent, in the API and the map | 14, 15      |
| **Next**  | **History**          | What changed, and statistics over time                            | 8, 9        |
| **Next**  | **MCP server**       | AI assistants query the same data, cells included                 | 7           |
| **Next**  | **Stable API (1.0)** | The contract's rule, promised in writing                          | 16          |
| **Later** | —                    | Estimated coverage, speed tests, community features               | Not planned |

- **Now:** [step 15](#step-15-cells-on-the-map), the cells on the map. The
  API serves them since step 14
  ([decision 47](decisions.md#47-cells-in-the-api-per-station-by-area-per-file)),
  and as vector tiles since the start of step 15
  ([decision 49](decisions.md#49-cells-tiles-a-point-per-cell-then-per-position));
  each station's page shows its cells, and the map draws them, filtered by
  band, with a sheet per station that shows its directions and cells.
- **Waiting on OFCOM:** Salt's file, Sunrise's six empty columns, and columns
  AB to AG, asked again on 5 Dec 2026. Power (K) and correction factor (W)
  wait for a judgment of the Federal Administrative Court. Details in
  [data-sources.md](data-sources.md). None of it blocks a milestone.

The maintainer merges release-please's pull request when a step changes what
users see, or when fixes are worth shipping. The released versions and what
each holds are in [CHANGELOG.md](../CHANGELOG.md).

## All steps

Numbers never change, since pull requests and commits cite them; the order
below is the order of work.

| #   | Step                                  | Milestone     | Status  |
| --- | ------------------------------------- | ------------- | ------- |
| 1   | Go foundation: `parse` and the parser | Public map    | Done    |
| 2   | Database and import                   | Public map    | Done    |
| 3   | Public API                            | Public map    | Done    |
| 4   | Website and map                       | Public map    | Done    |
| 5   | API documentation page                | Public map    | Done    |
| 6   | Online at swisscoverage.ch            | Public map    | Done    |
| 10  | Releases with release-please          | Public map    | Done    |
| 11  | Antenna database documented           | Antenna files | Done    |
| 12  | Antenna database archived             | Antenna files | Done    |
| 13  | Parser for the antenna database       | Antenna files | Done    |
| 14  | Cells in the database and the API     | Cells         | Done    |
| 15  | Cells on the map                      | Cells         | **Now** |
| 8   | Visible history                       | History       | Planned |
| 9   | Statistics and downloads              | History       | Planned |
| 7   | MCP server                            | MCP server    | Planned |
| 16  | Stable API                            | Stable API    | Planned |

What each finished step added, measured and proved is in its pull requests
and in [CHANGELOG.md](../CHANGELOG.md).

## Steps to come

Each step is one pull request, or a short series. It is done when its "Done
when" is true on `main`, and the pull request that finishes it updates this
page.

### Step 15. Cells on the map

- **Adds:** first the cells' vector tiles
  ([decision 48](decisions.md#48-vector-tiles-move-to-the-maps-step)), done:
  `GET /v1/cells/tiles/{z}/{x}/{y}`
  ([decision 49](decisions.md#49-cells-tiles-a-point-per-cell-then-per-position));
  then where the cells point, a sheet per station with its cells, filters by
  band, and the cells the public file leaves out, marked as such. Before the map calls the tiles,
  Cloudflare's rate limit leaves them out and its cache keeps them, as
  decision 49 says.
- **Progress:** the tiles; a station's page with its cells, their file and
  where each points; the map's cells: below zoom 12 a circle per place, the
  larger the more cells, from zoom 12 a sector per direction of a station, in
  its operator's colour
  ([decision 50](decisions.md#50-the-map-draws-a-sector-per-direction)),
  those no public site has white inside, filters by band and technology kept
  in the address, and a legend, folded to a button, that names whose file is
  missing and unfolds to each file's date; a sheet per station with a rose of
  its directions, which filters the list of its cells, and the same direction
  stands out on the map. Cloudflare is set as decision 49 asks. The step is
  done once this is on the public site.
- **Done when:** a station on the public site shows its cells and where each
  points, with the date of their file, and the map says when an operator's
  data is missing.

**Rule for the cells:** the API and the website say, wherever they show
cells, which operators have none, Salt included until its file is in. A map of
two operators out of three, shown without saying so, would mislead.

### Step 8. Visible history

- **Adds:** endpoints for what was added, removed or changed between two
  dates; the deployment map on the website.
- **Done when:** the site shows, for any period since the archive started,
  the sites that appeared, disappeared or changed.

### Step 9. Statistics and downloads

- **Adds:** charts per operator and technology over time; downloads of the
  current data and of each chart's series, in open formats.
- **Decides:** the source of cantons and municipalities. It goes into
  [data-sources.md](data-sources.md) before any code uses it.
- **Done when:** each chart's series can be downloaded, every value with the
  snapshot it comes from.

### Step 7. MCP server

- **Adds:** the `mcp` command, with a client generated from `openapi.json`; a
  test that fails if `internal/mcp` imports the API, the store or a database
  driver; its deployment, without database credentials.
- **Done when:** an assistant connected over Streamable HTTP answers "which
  sites are within 1 km of these coordinates, from which operators, and on
  which bands" from live data.

### Step 16. Stable API

- **Adds:** a review of `openapi.json` for anything that should not be
  promised as it is; on the API page, the rule the contract already follows
  (it may add, never remove or change) and a policy for deprecating a field or
  an endpoint, with its notice period; `Release-As: 1.0.0` in the step's
  commit, so that release-please proposes `1.0.0`.
- **Done when:** the API page says what 1.0 promises and how a change to it
  is announced. Merging the release pull request that follows releases
  `v1.0.0`.

## Later

Not planned in detail, and not before 1.0: estimated coverage computed with the
terrain (likely a separate Python job), speed tests contributed by users, and
community features.

## Keeping the docs true

A pull request that makes something on these pages wrong fixes it in the same
pull request:

- `AGENTS.md`: the Proof section when something new runs (how to run it
  against throwaway data, and which commands are off limits), the risk paths
  when files move.
- `docs/security/threat-model.md`: when a database, an API, a server or a
  deployment is added.
- `docs/architecture.md`: a part that moves from planned to exists.
