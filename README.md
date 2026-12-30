# swisscoverage

An open map of mobile network antennas in Switzerland, with a public API, built
on OFCOM's open data.

- **Map:** [swisscoverage.ch](https://swisscoverage.ch)
- **API:** [api.swisscoverage.ch](https://api.swisscoverage.ch/v1/snapshots),
  documented at [swisscoverage.ch/en/api](https://swisscoverage.ch/en/api)
- **Daily archive:** [swisscoverage-data](https://github.com/mathieumaf/swisscoverage-data)

> **Early development.** The map and the API are online, with cells and
> bands from OFCOM's antenna database for the operators whose files are in.
> The site shows what changed between any two days since 23 November 2026, the
> number of sites over time, per canton and per municipality, and each
> operator's cells, per technology.
> Now: statistics and downloads. See the [roadmap](docs/roadmap.md).

## Why

Where Swisscom, Sunrise and Salt have antennas, and what they transmit, is
public in Switzerland, but published as a raw file few people can read, and
the tools built on it are closed. swisscoverage makes it open and easy to use:
a map, an API, an MCP server, and the full history.

The project is independent of the operators and of OFCOM.

## Data

OFCOM's daily open data: about 23,000 sites with their operator, position,
technologies, type and power class. Frequencies and directions come from
OFCOM's antenna database, obtained under the Freedom of Information Act, and
are in the API and on the map for Swisscom, Sunrise and Salt; exact powers
are still withheld.
Every source and its terms: [docs/data-sources.md](docs/data-sources.md).

Source of the antenna data: Federal Office of Communications OFCOM.

## How it is built

| Part        | Tech                                  | Where      |
| ----------- | ------------------------------------- | ---------- |
| API, import | Go, one program with several commands | `backend/` |
| Website     | TypeScript, Astro, React, MapLibre    | `web/`     |
| Database    | PostgreSQL with PostGIS               | `deploy/`  |
| Production  | Kubernetes and Helm, at Infomaniak    | `deploy/`  |

| Doc                                  | Read it to know                           |
| ------------------------------------ | ----------------------------------------- |
| [Roadmap](docs/roadmap.md)           | What is done and what comes next          |
| [Architecture](docs/architecture.md) | How it fits together, where a change goes |
| [Decisions](docs/decisions.md)       | Why each choice was made                  |
| [Data sources](docs/data-sources.md) | Which data we may use, and its quirks     |
| [Contributing](CONTRIBUTING.md)      | How to set up, check and propose a change |

## Run it locally

Needs Go (see `backend/go.mod`), Docker and [Bun](https://bun.sh) 1.5.0.

```sh
docker compose -f deploy/compose.yaml up -d --wait     # the database

cd backend
export DATABASE_URL=postgres://swisscoverage:swisscoverage@127.0.0.1:54320/swisscoverage
go run ./cmd/swisscoverage migrate                     # create the tables
go run ./cmd/swisscoverage ingest                      # load the archive
go run ./cmd/swisscoverage serve                       # API on http://127.0.0.1:8080/v1/
```

In another terminal, from the root of the repository:

```sh
cd web && bun install && bun run dev                   # site on http://127.0.0.1:4321/
```

## Licence

Code: [AGPL-3.0-only](LICENSE). If you run a modified version as a network service,
you must offer its source to its users. Data keeps the terms of its source.
