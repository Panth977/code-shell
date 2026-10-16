.PHONY: all web build run docker check

all: web build

web:
	cd web && npm ci --no-audit --no-fund && npm run build
	touch internal/web/dist/.keep   # vite empties dist; the placeholder lets a fresh clone compile

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o codeshell ./cmd/codeshell

# local run against ./.dev/code (password: dev)
run: build
	mkdir -p .dev/code .dev/state
	CODESHELL_CODE_DIR=.dev/code CODESHELL_STATE_DIR=.dev/state CODESHELL_PASSWORD=dev ./codeshell

check:
	go vet ./...
	cd web && npm run check

docker:
	docker build -t codeshell .
