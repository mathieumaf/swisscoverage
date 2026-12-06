# Roadmap

What is done, what comes next, and when a step counts as done. Why each choice
was made is in [decisions.md](decisions.md).

## At a glance

| Version   | Goal                                                      | Status                                       |
| --------- | --------------------------------------------------------- | -------------------------------------------- |
| **0.1**   | OFCOM's public file on a map, behind a public API         | **Done.** Online since 30 Nov 2026, `v0.1.0` |
| **0.2**   | MCP server, visible history, statistics                   | **Next:** step 7                             |
| **1.0**   | Detailed data from OFCOM's antenna database: cells, bands | **Started:** steps 11 to 13 done             |
| **Later** | Estimated coverage, speed tests, community features       | Not planned                                  |

- **Next:** [step 7](#step-7-mcp-server), the MCP server.
- **Alongside:** [step 14](#step-14-cells-in-the-database-and-the-api), the
  cells in the database and the API.
- **Waiting on OFCOM:** Salt's file, Sunrise's six empty columns, and columns
  AB to AG, asked again on 5 Dec 2026. Power (K) and correction factor (W)
  wait for a judgment of the Federal Administrative Court. Details in
  [data-sources.md](data-sources.md).

Version numbers name milestones. Release numbers follow the commit titles
([decision 39](decisions.md)), so a `0.3.0` may ship before 1.0.

## All steps

| #   | Step                                  | Version | Status   |
| --- | ------------------------------------- | ------- | -------- |
| 1   | Go foundation: `parse` and the parser | 0.1     | Done     |
| 2   | Database and import                   | 0.1     | Done     |
| 3   | Public API                            | 0.1     | Done     |
| 4   | Website and map                       | 0.1     | Done     |
| 5   | API documentation page                | 0.1     | Done     |
| 6   | Online at swisscoverage.ch            | 0.1     | Done     |
| 7   | MCP server                            | 0.2     | **Next** |
| 8   | Visible history                       | 0.2     | Planned  |
| 9   | Statistics and downloads              | 0.2     | Planned  |
| 10  | Releases with release-please          | 0.2     | Done     |
| 11  | Antenna database documented           | 1.0     | Done     |
| 12  | Antenna database archived             | 1.0     | Done     |
| 13  | Parser for the antenna database       | 1.0     | Done     |
| 14  | Cells in the database and the API     | 1.0     | Planned  |
| 15  | Cells on the map                      | 1.0     | Planned  |

What each finished step added, measured and proved is in its pull requests
and in [CHANGELOG.md](../CHANGELOG.md).

## Steps to come

Each step is one pull request, or a short series. It is done when its "Done
when" is true on `main`, and the pull request that finishes it updates this
page.

### Step 7. MCP server

- **Adds:** the `mcp` command, with a client generated from `openapi.json`; a
  test that fails if `internal/mcp` imports the API, the store or a database
  driver; its deployment, without database credentials.
- **Done when:** an assistant connected over Streamable HTTP answers "which
  sites are within 1 km of these coordinates, and from which operators" from
  live data.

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

### Step 14. Cells in the database and the API

- **Adds:** each operator's file and its cells in the schema, a cell linked to
  its site when the public file has one ([decision 11](decisions.md)) and kept
  when it has none; their import, checked like the snapshots
  ([decision 19](decisions.md)); endpoints for a station's cells and for the
  cells in an area, by band; vector tiles ([decision 12](decisions.md)).
- **Decides:** how a cell is matched to its site without guessing, when
  positions differ by a few metres or no code matches; the order of the files,
  per operator by the date of their state; how a file sent again for the same
  state is taken in; that a delivery without an operator's file leaves that
  operator's cells as they are; how a cell's history is kept
  ([decision 18](decisions.md)).
- **Done when:** the API answers a station's cells, each with its source file,
  that file's date and OFCOM's attribution, and says which operators have
  none.

### Step 15. Cells on the map

- **Adds:** antenna beams, a sheet per antenna, filters by band, and the cells
  the public file leaves out, marked as such.
- **Done when:** a station on the public site shows its cells and where each
  points, with the date of their file, and the map says when an operator's
  data is missing.

**Rule for 1.0:** nothing of the detailed data reaches the API or the website
before Salt's file is in, unless each of them says that Salt's data is
missing. A map of two
operators out of three, shown without saying so, would mislead.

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
