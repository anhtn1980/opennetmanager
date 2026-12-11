# onm-server container image (CARD-M1-45; ADR-009; SPEC-004 SEC-073, SEC-081).
#
# Build from the repository root with `make image`; .dockerignore at the root
# limits the context. Every base image is pinned by the digest of its multi-arch
# index (Dependabot proposes updates). Both build stages run on the build host
# and Go cross-compiles, so no emulation is needed for other platforms.
#
# Build arguments are recorded in the image history: never pass a secret as one.

# --- web UI ------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM docker.io/library/node:24.23.0-trixie-slim@sha256:83079001d4ca6bf276035aa1c7b819b9542fc87a858a4fdc52ccc014bbf92143 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
# Install scripts are never run (SEC-080).
RUN --mount=type=cache,target=/root/.npm npm ci --ignore-scripts --no-audit --no-fund
COPY web/ ./
# Builds dist/ and checks it for foreign origins, inline scripts and eval.
RUN npm run build

# --- server ------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27.5-trixie@sha256:523e75d7317f946a01ec5c2be132f9b54a7440a23c82cc1c05410652921e8001 AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
ARG DATE=unknown
WORKDIR /src
COPY . .
# The server embeds web/dist: take only what the web stage has just built.
RUN rm -rf web/dist
COPY --from=web /src/web/dist web/dist
RUN test -s web/dist/index.html
# -w drops DWARF but keeps the symbol table, which the binary vulnerability scan
# uses to tell which vulnerable functions are linked in.
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" GOFLAGS=-mod=readonly \
	go build -trimpath -buildvcs=false \
	-ldflags "-w -X github.com/anhtn1980/opennetmanager/internal/version.Version=$VERSION -X github.com/anhtn1980/opennetmanager/internal/version.Commit=$COMMIT -X github.com/anhtn1980/opennetmanager/internal/version.Date=$DATE" \
	-o /out/onm-server ./cmd/onm-server
RUN mkdir /out/data

# --- runtime -----------------------------------------------------------------
# No shell and no package manager; CA certificates and time zones included.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
ARG VERSION=dev
ARG COMMIT=unknown
LABEL org.opencontainers.image.title="onm-server" \
	org.opencontainers.image.source="https://github.com/anhtn1980/opennetmanager" \
	org.opencontainers.image.licenses="Apache-2.0" \
	org.opencontainers.image.version="$VERSION" \
	org.opencontainers.image.revision="$COMMIT"
COPY --from=build /out/onm-server /onm-server
COPY LICENSE NOTICE /licenses/
# Default data_dir. A new named volume mounted here inherits this owner and mode,
# so the server can write to it while the root filesystem is read-only.
COPY --from=build --chown=65532:65532 --chmod=0700 /out/data /var/lib/onm
USER 65532:65532
ENTRYPOINT ["/onm-server"]
