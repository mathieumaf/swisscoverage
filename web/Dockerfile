# syntax=docker/dockerfile:1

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
FROM --platform=$BUILDPLATFORM oven/bun:1.4.5@sha256:3aa040e5445efa09d75bb428a64ba50db13e2b3ac9b6b0c7f145615f62b2ee18 AS build
ENV ASTRO_TELEMETRY_DISABLED=1
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
RUN --mount=type=cache,target=/root/.bun/install/cache bun install --frozen-lockfile
COPY openapi.json /src/openapi.json
COPY web/ ./
RUN bun run build

# The packages the server loads, without the development tools, installed for
# the image's platform.
FROM oven/bun:1.4.5@sha256:3aa040e5445efa09d75bb428a64ba50db13e2b3ac9b6b0c7f145615f62b2ee18 AS dependencies
WORKDIR /app
COPY web/package.json web/bun.lock ./
RUN --mount=type=cache,target=/root/.bun/install/cache bun install --frozen-lockfile --production

# No shell and no package manager: Bun, the server and its packages, and an
# unprivileged user.
FROM oven/bun:1.4.5-distroless@sha256:3a210956422ad81cf7532e1fc1f2eb9275d6ef4c2337a9d25d530f798e80726a
WORKDIR /app
COPY --from=dependencies /app/node_modules ./node_modules
COPY --from=build /src/web/dist ./dist
COPY web/package.json web/server.ts ./
# The server listens on every interface of the container, which is not this
# machine's: the port is published where the one who runs it decides.
# SWISSCOVERAGE_API_URL, the origin of the API, is given when it runs.
ENV NODE_ENV=production ASTRO_TELEMETRY_DISABLED=1 HOST=0.0.0.0 PORT=4321
USER 65532:65532
EXPOSE 4321
# server.ts starts the server, and stops it on SIGTERM.
ENTRYPOINT ["/usr/local/bin/bun", "./server.ts"]

LABEL org.opencontainers.image.title="swisscoverage-web" \
      org.opencontainers.image.description="The website and the map of swisscoverage" \
      org.opencontainers.image.source="https://github.com/mathieumaf/swisscoverage" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
