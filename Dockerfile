FROM golang:1.26.1-alpine AS builder

WORKDIR /build
ENV GOEXPERIMENT=jsonv2

COPY go.mod go.sum ./
RUN go mod download

COPY exchange-clients ./exchange-clients
COPY internal ./internal
COPY services ./services
COPY scripts ./scripts
RUN --mount=type=cache,target=/root/.cache/go-build sh scripts/build-backend.sh /out

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/ /usr/local/bin/
COPY --chmod=755 scripts/migrate-all.sh /usr/local/bin/migrate-all
COPY --chmod=755 scripts/wait-for.sh /usr/local/bin/wait-for
COPY --chmod=755 scripts/restart-when-ready.sh /usr/local/bin/restart-when-ready
