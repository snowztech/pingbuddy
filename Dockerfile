# The dashboard and the Go binary build once on the runner's own platform, then
# Go cross-compiles, instead of running npm and go under emulation per platform.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
ARG VERSION=dev TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
COPY --from=web /web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/pingbuddy .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 pingbuddy \
    && adduser -S -D -H -u 10001 -G pingbuddy pingbuddy \
    && mkdir -p /data \
    && chown pingbuddy:pingbuddy /data

COPY --from=builder /out/pingbuddy /usr/local/bin/pingbuddy

ENV DATA_DIR=/data PINGBUDDY_INSTALL=docker
USER pingbuddy
VOLUME /data
EXPOSE 8080 80 443

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["pingbuddy", "healthcheck"]

ENTRYPOINT ["pingbuddy"]
