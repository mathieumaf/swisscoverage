# The backend image: the swisscoverage program, alone, which runs as the API,
# the import and the migrations, each with its own command. Built from the
# root of the repository:
#
#   docker build -f backend/Dockerfile -t swisscoverage-backend .
#
# Each base image is pinned: the tag is for people, the digest is what runs.

# The Go of backend/go.mod. GOTOOLCHAIN=local fails the build when go.mod asks
# for a newer one, instead of downloading it. The alpine variant, a quarter of
# the size, holds no C compiler, which CGO_ENABLED=0 does without.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS modules
ENV GOTOOLCHAIN=local CGO_ENABLED=0
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

FROM modules AS build
COPY backend/ ./
# Go cross-compiles: the build runs on the machine's own platform and produces
# a program for the image's. A static program, without the paths of this
# machine or the repository's state, which .dockerignore leaves out.
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false -ldflags='-s -w' -o /out/swisscoverage ./cmd/swisscoverage

# No shell and no package manager: the program, the certificates it checks
# the archive's server against, and an unprivileged user, by its number, so
# that Kubernetes can check that it is not root.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/swisscoverage /swisscoverage
USER 65532:65532
# serve listens on 127.0.0.1:8080 unless told otherwise. In a container, run
# it with `serve -listen :8080`: the container's own interface is not this
# machine's, and the port is published where the one who runs it decides.
EXPOSE 8080
ENTRYPOINT ["/swisscoverage"]

LABEL org.opencontainers.image.title="swisscoverage-backend" \
      org.opencontainers.image.description="The API, the import and the migrations of swisscoverage" \
      org.opencontainers.image.source="https://github.com/mathieumaf/swisscoverage" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
