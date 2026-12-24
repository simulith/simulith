# npm ci on TARGETPLATFORM under QEMU (linux/arm64) can SIGILL; deps are pure JS.
FROM --platform=$BUILDPLATFORM node:20-alpine AS node_deps
WORKDIR /deps
COPY nodejs/package.json nodejs/package-lock.json ./
RUN npm ci --omit=dev

FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS builder

# Provided by Docker buildx for multi-arch builds; empty on a classic
# `docker build`, which makes the Go build target the native platform.
ARG TARGETOS
ARG TARGETARCH

# Optional build metadata, injected into the binary via ldflags.
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -ldflags "-s -w -X github.com/simulith/simulith/runtime/cli.version=${VERSION} -X github.com/simulith/simulith/runtime/cli.commit=${COMMIT} -X github.com/simulith/simulith/runtime/cli.date=${DATE}" \
    -o /simulith ./cmd/simulith

# Keep in sync with Dockerfile.release, which ships the same runtime layer but
# copies a prebuilt binary instead of compiling one.
FROM alpine:3.20

RUN apk add --no-cache ca-certificates docker-cli nodejs \
    && addgroup -S simulith \
    && adduser -S simulith -G simulith

WORKDIR /app
RUN mkdir -p /app/.simulith \
    && chown -R simulith:simulith /app

COPY nodejs/package.json nodejs/package-lock.json /opt/simulith/nodejs/
COPY --from=node_deps /deps/node_modules /opt/simulith/nodejs/node_modules
RUN chown -R simulith:simulith /opt/simulith

COPY --from=builder /simulith /usr/local/bin/simulith
RUN chmod 755 /usr/local/bin/simulith

COPY LICENSE NOTICE THIRD_PARTY_LICENSES.md TRADEMARKS.md /licenses/simulith/

ENV SIMULITH_HOST=0.0.0.0
ENV SIMULITH_PORT=4566
EXPOSE 4566

HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:4566/health || exit 1

USER simulith

ENTRYPOINT ["simulith", "start"]
