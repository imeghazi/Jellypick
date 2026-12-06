# Stage 1: the interface. The build runs with the same package manager and the
# same lockfile the project pins, so the bundle is reproducible.
FROM oven/bun:1 AS web

WORKDIR /src/web

COPY backend/web/package.json backend/web/bun.lock ./
RUN bun install --frozen-lockfile

COPY backend/web ./
RUN bun run build

# Stage 2: the API. The compiled interface is copied in before the build so the
# embed directive finds it and the binary serves both on one origin.
FROM golang:1.27-alpine AS build

WORKDIR /src

COPY backend/go.mod backend/go.sum ./
RUN go mod download

COPY backend ./
COPY --from=web /src/web/dist ./web/dist

# The SQLite driver is pure Go, so the binary is static and needs no loader.
ENV CGO_ENABLED=0

# The version is written in one place, backend/web/package.json, and stamped
# into the binary here. The build stops if it cannot be read, so an image never
# ships without one.
RUN VERSION="$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' web/package.json | head -n 1)" \
    && test -n "$VERSION" \
    && echo "building jellypick $VERSION" \
    && go build -trimpath \
        -ldflags="-s -w -X github.com/imeghazi/jellypick/backend/internal/buildinfo.Version=$VERSION" \
        -o /jellypick ./cmd/jellypick

# Stage 3: the runtime, carrying nothing but the binary. It runs as the
# unprivileged user the image provides, so the database directory has to be
# writable by that user before the container starts.
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /jellypick /jellypick

ENV PORT=8080

EXPOSE 8080
USER 65532:65532

ENTRYPOINT ["/jellypick"]