FROM golang:1.23 AS builder

WORKDIR /app

# Cache deps
COPY go.* /app/
RUN go mod download

# Build
COPY . /app
RUN --mount=type=cache,target=/root/.cache go build -o build/sourcehub_err_producer

# Runtime
FROM debian:bookworm-slim

RUN useradd --system producer
USER producer

COPY --from=builder /app/build/sourcehub_err_producer /usr/local/bin/sourcehub_err_producer

ENTRYPOINT ["sourcehub_err_producer"]
