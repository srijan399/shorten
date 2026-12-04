FROM golang:1.26-bookworm AS builder

WORKDIR /src

# Keep dependency downloads cached when only application source changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/shortener .

FROM debian:bookworm-slim AS runtime

# Trust certificates for TLS connections to external services.
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=builder /out/shortener /app/shortener

# Run with an unprivileged numeric user and group.
USER 65532:65532

EXPOSE 8090
ENTRYPOINT ["/app/shortener"]
