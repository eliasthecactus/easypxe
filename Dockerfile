# syntax=docker/dockerfile:1
# Build stages run on the build machine; only the final stage is per platform.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
RUN apk add --no-cache curl
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN ./scripts/fetch-assets.sh
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/easypxe ./cmd/easypxe

FROM alpine:3.25
# samba: the read-only share Windows Setup installs from; 7zip: ISO import
RUN apk add --no-cache ca-certificates tzdata samba-server samba-common-tools 7zip \
 && rm -f /etc/samba/smb.conf
COPY --from=build /out/easypxe /usr/local/bin/easypxe
ENV EASYPXE_DATA_DIR=/data \
    TZ=Europe/Zurich
VOLUME /data
# DHCP, proxyDHCP, TFTP, HTTP boot, web UI (HTTPS), SMB
EXPOSE 67/udp 4011/udp 69/udp 8080/tcp 8443/tcp 445/tcp
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s \
  CMD wget -q -O /dev/null "http://127.0.0.1:${EASYPXE_BOOT_PORT:-8080}/healthz" || exit 1
LABEL org.opencontainers.image.source="https://github.com/eliasthecactus/easypxe" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.description="Simple PXE boot server with a web UI"
ENTRYPOINT ["/usr/local/bin/easypxe"]
