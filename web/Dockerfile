# The web image: the website, rendered by Astro's standalone server, which Bun
# runs. Built from the root of the repository, since the website is built
# from openapi.json:
#
#   docker build -f web/Dockerfile -t swisscoverage-web .
#
# Each base image is pinned: the tag is for people, the digest is what runs.
# The Bun is the one of `packageManager` in the root package.json.

# The build turns the sources into JavaScript, the same on every platform: it
# runs on the machine's own.
FROM --platform=$BUILDPLATFORM oven/bun:1.5.0@sha256:01967713f1169462f5d7a800801b3371a1061262bb44b9425a9049cee5d8eed8 AS build
ENV ASTRO_TELEMETRY_DISABLED=1
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN --mount=type=cache,target=/root/.bun/install/cache bun install --frozen-lockfile
COPY openapi.json /src/openapi.json
COPY web/ ./
RUN bun run build

# No shell, no package manager and no node_modules: Bun, the server, which
# its build bundles with every package it uses (web/astro.config.ts), and an
# unprivileged user.
FROM oven/bun:1.5.0-distroless@sha256:68cb4fac8a13b70a8f4921ef471fef7978959debf5b7381210665a873b354df2
WORKDIR /app
COPY --from=build /src/web/dist ./dist
COPY web/server.ts ./
# The server listens on every interface of the container, which is not this
# machine's: the port is published where the one who runs it decides.
# SWISSCOVERAGE_API_URL, the origin of the API that browsers call, is given
# when it runs, and SWISSCOVERAGE_SERVER_API_URL, the one the server calls
# instead, when it differs.
ENV NODE_ENV=production ASTRO_TELEMETRY_DISABLED=1 HOST=0.0.0.0 PORT=4321
USER 65532:65532
EXPOSE 4321
# server.ts starts the server, and stops it on SIGTERM.
ENTRYPOINT ["/usr/local/bin/bun", "./server.ts"]

LABEL org.opencontainers.image.title="swisscoverage-web" \
      org.opencontainers.image.description="The website and the map of swisscoverage" \
      org.opencontainers.image.source="https://github.com/mathieumaf/swisscoverage" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
