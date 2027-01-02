# syntax=docker/dockerfile:1

FROM node:24-alpine AS web-builder
WORKDIR /src/web
ENV COREPACK_ENABLE_DOWNLOAD_PROMPT=0

COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
COPY web/tools/openapi/package.json ./tools/openapi/
RUN corepack enable && pnpm install --frozen-lockfile --filter learningwiki-web

COPY web/ ./
RUN pnpm run build

FROM golang:1.27.5-alpine AS go-builder
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY docs/ ./docs/
COPY internal/ ./internal/
COPY --from=web-builder /src/web/dist ./internal/webui/dist

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=
RUN CGO_ENABLED=0 go build -trimpath \
	-ldflags "-s -w -X learningwiki/internal/buildinfo.Version=${VERSION} -X learningwiki/internal/buildinfo.Commit=${COMMIT} -X learningwiki/internal/buildinfo.BuildTime=${BUILD_TIME}" \
	-o /out/learningwiki ./cmd/learningwiki

FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata \
	&& addgroup -g 1000 -S learningwiki \
	&& adduser -u 1000 -S -G learningwiki -h /home/learningwiki learningwiki \
	&& mkdir -p /data \
	&& chown learningwiki:learningwiki /data

COPY --from=go-builder /out/learningwiki /usr/local/bin/learningwiki
COPY --chmod=755 scripts/docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

ENV XDG_DATA_HOME=/data \
	XDG_CONFIG_HOME=/tmp/learningwiki-config

USER learningwiki
WORKDIR /data
EXPOSE 8765
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
	CMD wget -qO- http://127.0.0.1:8765/readyz >/dev/null 2>&1 || exit 1

ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
CMD ["learningwiki", "mcp", "http"]
