# codeshell: a lightweight browser workspace (editor + terminals + supervised start.sh).
#
#   docker run -d -p 8080:8080 -e CODESHELL_PASSWORD=secret -v myapp-code:/code ghcr.io/panth977/code-shell:latest
#   (or build it: docker build -t codeshell .)

# --- UI ----------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build   # writes ../internal/web/dist

# --- server ------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS server
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY --from=web /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags '-s -w' -o /codeshell ./cmd/codeshell

# --- runtime -----------------------------------------------------------------
# Debian so start.sh can `apt-get install` whatever runtime the integration needs.
FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends tini bash ca-certificates curl git procps less nano \
 && rm -rf /var/lib/apt/lists/*
COPY --from=server /codeshell /usr/local/bin/codeshell
ENV CODESHELL_ADDR=:8080 \
    CODESHELL_CODE_DIR=/code \
    CODESHELL_STATE_DIR=/var/lib/codeshell \
    SHELL=/bin/bash \
    LANG=C.UTF-8
WORKDIR /code
VOLUME ["/code"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1
# tini reaps orphans left by terminals and start.sh, and forwards stop signals
ENTRYPOINT ["/usr/bin/tini", "--"]
CMD ["codeshell"]
