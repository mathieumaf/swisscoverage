# Contributing

Fixes, docs, data corrections and focused features are welcome. For anything
bigger than a fix, open an issue first. Everything in the repository is in
English.

## Setup

Needs Go (see `backend/go.mod`), Docker and [Bun](https://bun.sh) 1.4.5.

```sh
git clone https://github.com/mathieumaf/swisscoverage.git
cd swisscoverage
bun install && (cd web && bun install)
docker compose -f deploy/compose.yaml up -d --wait    # local database, port 54320
```

The local database holds nothing that cannot be reloaded:
`docker compose -f deploy/compose.yaml down -v` throws it away.

## Checks

Run these before you push. CI runs the same.

| Run in     | Command                 | Good when                    |
| ---------- | ----------------------- | ---------------------------- |
| `backend/` | `CI=true go test ./...` | `ok` for each package        |
| `backend/` | `go vet ./...`          | prints nothing               |
| `backend/` | `gofmt -l .`            | prints nothing               |
| `backend/` | `go mod tidy -diff`     | prints nothing               |
| `backend/` | `go generate ./...`     | `git status` shows no change |
| root       | `bun run check`         | `No fixes applied.`          |
| `web/`     | `bun run generate`      | `git status` shows no change |
| `web/`     | `bun run check`         | `0 errors`                   |
| `web/`     | `bun test`              | `0 fail`                     |
| `web/`     | `bun run build`         | `Complete!`                  |

Without `CI=true`, the database tests are skipped when the database is down.
`gofmt -w .` and `bun run format` fix formatting. How to try each part against
real data is in the Proof section of [AGENTS.md](AGENTS.md).

## The rules that matter

- **A behaviour change comes with a test** that fails without it.
- **The parser stays pure**: no network, files, env, database or clock. A
  parser change comes with a small real sample in `testdata/`.
  `go test ./internal/ofcom -update` rewrites the golden files: read the diff.
- **The schema changes by a new migration**, never by editing a merged one,
  and keeps the previous program working: add with a default, don't rename or
  remove.
- **Queries go in `backend/internal/store/queries.sql`**, then
  `go generate ./...`. Commit the generated code.
- **The API contract only grows.** After an API change, run
  `go run ./cmd/swisscoverage openapi > ../openapi.json` in `backend/`, then
  `bun run generate` in `web/`, and commit both.
- **The website reads the project's data only through the public API**,
  never from backend code or the database.
- **Every text exists in four languages.** Add it to
  `web/src/i18n/messages/en.ts` first; type checks fail until fr, de and it
  have it.
- **Data must come from a source in [docs/data-sources.md](docs/data-sources.md).**
  Never scraped, even as a test fixture. A new source needs an issue first.

Where code goes: [docs/architecture.md](docs/architecture.md#where-a-change-belongs).

## Pull requests

- One change per pull request.
- Title in [Conventional Commits](https://www.conventionalcommits.org) form,
  such as `fix: read sites published without a type`. It becomes the squashed
  commit; `feat` and `fix` titles become the changelog and set the next
  version.
- Say how you checked it: the commands and what they printed.
- Update the docs in the same pull request.

By opening a pull request you agree to publish it under the
[AGPL-3.0-only](LICENSE). There is no contributor agreement to sign. Follow the [code of conduct](CODE_OF_CONDUCT.md), and
report security issues through [SECURITY.md](SECURITY.md), not in a public
issue.
