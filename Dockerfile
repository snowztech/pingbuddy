FROM golang:1.26-alpine AS builder
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/pingbuddy .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 pingbuddy \
    && adduser -S -D -H -u 10001 -G pingbuddy pingbuddy \
    && mkdir -p /data \
    && chown pingbuddy:pingbuddy /data

COPY --from=builder /out/pingbuddy /usr/local/bin/pingbuddy

ENV DATA_DIR=/data
USER pingbuddy
VOLUME /data
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

ENTRYPOINT ["pingbuddy"]
