# syntax=docker/dockerfile:1.7
#
# fish without a window, for servers, NAS boxes and routers: `fish daemon`
# with the mihomo core beside it, on distroless's glibc base. See
# docs/docker.md.
#
#   docker build -t fish .
#   docker run -d --name fish -p 7899:7899 -v fish:/data fish
#
# Every stage but the last runs on the build machine and cross-compiles,
# so a multi-arch build needs no emulation.

ARG GO_VERSION=1.27.3

# ---- the core and the geo data, which change less often than the code ----
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm AS core
ARG TARGETARCH
ARG TARGETVARIANT
WORKDIR /src
COPY scripts/fetch-core.sh scripts/
# amd64's "v1" build runs on every x86-64 CPU (the default needs AVX2);
# 32-bit ARM is v7.
RUN case "$TARGETARCH" in \
      amd64) export MIHOMO_VARIANT=v1 ;; \
      arm) export GOARCH=armv7 ;; \
    esac; \
    GOOS=linux GOARCH="${GOARCH:-$TARGETARCH}" ./scripts/fetch-core.sh \
 && mkdir -p /out/opt/fish/bin \
 && mv resources/linux-*/bin/mihomo /out/opt/fish/bin/mihomo \
 && mv resources/geo resources/licenses /out/opt/fish/

# ---- fish itself ----
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm AS build
ARG TARGETARCH
ARG TARGETVARIANT
WORKDIR /src
COPY go.mod go.sum ./
# go.mod replaces these modules with directories, so go mod download reads
# their go.mod.
COPY third_party/mygo/go.mod third_party/mygo/
COPY process/go.mod process/
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
# The flags `mygo build` links (packageFlags in MyGo): Linux executables
# carry no metadata of their own, so the name and the version are these.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    version=$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' mygo.json | head -n1) \
 && m=github.com/egoist/mygo \
 && CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -o /out/opt/fish/fish \
      -ldflags "-s -w -X $m.production=1 -X $m.packageName=fish -X $m.packageVersion=$version -X $m.packageIdentifier=dev.fish.app" . \
 && mkdir -p /out/opt/fish/licenses/fish /out/data \
 && cp LICENSE PACKAGING-EXCEPTION.md /out/opt/fish/licenses/fish/

# ---- the image ----
# MyGo reaches system libraries through purego, so fish links glibc (the
# core is static): base-nossl is glibc, CA certificates and zoneinfo, and
# no shell or package manager.
FROM gcr.io/distroless/base-nossl-debian12
COPY --from=build /out/ /
COPY --from=core /out/ /

ARG VERSION=dev
LABEL org.opencontainers.image.title="fish" \
      org.opencontainers.image.description="fish without a window: a mihomo proxy with routes, a terminal interface and an MCP server for agents" \
      org.opencontainers.image.source="https://github.com/fish/fish" \
      org.opencontainers.image.url="https://fish.dev" \
      org.opencontainers.image.documentation="https://github.com/fish/fish/blob/main/docs/docker.md" \
      org.opencontainers.image.licenses="PolyForm-Noncommercial-1.0.0 AND GPL-3.0-only" \
      org.opencontainers.image.version="${VERSION}"

# FISH_CONTAINER: the defaults of a container (the proxy open to the LAN,
# no desktop to take over). FISH_CORE: the core above, by name.
# FISH_MCP_HTTP: MCP over HTTP for agents elsewhere, behind the token in
# /data/mcp-token (`fish mcp token`); reachable only where 7900 is published.
ENV PATH=/opt/fish \
    HOME=/data \
    FISH_DATA_DIR=/data \
    FISH_CONTAINER=1 \
    FISH_MCP_HTTP=:7900 \
    FISH_CORE=/opt/fish/bin/mihomo

VOLUME ["/data"]
WORKDIR /data
# 7899: the mixed (HTTP and SOCKS5) proxy port. 7900: MCP over HTTP (an
# empty FISH_MCP_HTTP turns it off).
EXPOSE 7899 7900
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD ["fish", "health"]
ENTRYPOINT ["fish"]
CMD ["daemon"]
