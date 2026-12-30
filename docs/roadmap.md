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
| Done      | **Cells**            | Cells and bands from the files OFCOM sent, in the API and the map | 14, 15      |
| **Now**   | **History**          | What changed, and statistics over time                            | 8, 9        |
| **Next**  | **MCP server**       | AI assistants query the same data, cells included                 | 7           |
| **Next**  | **Stable API (1.0)** | The contract's rule, promised in writing                          | 16          |
| **Later** | —                    | Estimated coverage, speed tests, community features               | Not planned |

- **Now:** [step 9](#step-9-statistics-and-downloads): the charts over time,
  the files of every station and every cell, and the counts per canton and
  municipality are on the site.
  Step 8 is done: the site and the API show what was added, removed or changed
  between two dates.
- **Waiting on OFCOM:** columns AB to AG, on which OFCOM has been consulting
  the operators since 11 Dec 2026, when Salt's file and Sunrise's six missing
  columns came. Power (K) and correction factor (W) wait for a judgment of
  the Federal Administrative Court. Details in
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
| 15  | Cells on the map                      | Cells         | Done    |
| 8   | Visible history                       | History       | Done    |
| 9   | Statistics and downloads              | History       | **Now** |
| 7   | MCP server                            | MCP server    | Planned |
| 16  | Stable API                            | Stable API    | Planned |

What each finished step added, measured and proved is in its pull requests
and in [CHANGELOG.md](../CHANGELOG.md).

## Rule for the cells

The API and the website say, wherever they show cells, which operators have
none: Salt had none until 11 Dec 2026. A map of two operators out of three,
shown without saying so, would mislead.

## Steps to come

Each step is one pull request, or a short series. It is done when its "Done
when" is true on `main`, and the pull request that finishes it updates this
page.

### Step 9. Statistics and downloads

- **Adds:** charts per operator and technology over time; downloads of the
  current data and of each chart's series, in open formats.
- **Decided:** cantons and municipalities come from
  [swisstopo's boundaries](data-sources.md#municipal-and-cantonal-boundaries-swisstopo).
- **Done when:** each chart's series can be downloaded, every value with the
  snapshot it comes from.
- **So far:** the API gives every snapshot's counts per operator and
  technology, as JSON and CSV
  ([decision 54](decisions.md#54-counts-over-time-in-one-response-and-one-table)),
  and the website draws them, each chart with its file
  ([decision 55](decisions.md#55-charts-draw-the-change-since-the-first-day)),
  after each operator's cells per technology, from its latest file
  ([decision 56](decisions.md#56-cells-per-operator-from-each-ones-latest-file)).
  Every current station is a file to download, with its snapshot on each line
  ([decision 57](decisions.md#57-every-station-as-a-table-in-one-file)).
  So is every cell of the latest antenna files, with its file on each line
  ([decision 58](decisions.md#58-every-cell-as-a-table-made-once-and-shared)).
  The API and the website count the sites of each canton and municipality,
  with a table of each
  ([decision 59](decisions.md#59-cantons-and-municipalities-from-the-position)).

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
