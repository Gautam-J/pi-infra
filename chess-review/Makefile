# make test needs a Postgres server for throwaway databases (postgres-test of
# the Pi, port 5433): CHESS_TEST_DATABASE_URL=postgres://user:password@host/postgres
export CHESS_TEST_DATABASE_URL
PKG ?= ./...

.PHONY: web build arm64 test install

# The Go binary embeds web/dist.
web:
	npm --prefix web ci
	npm --prefix web run build

build: web
	go build -trimpath -o bin/chess-review ./cmd/chess-review

# The binary for the Pi, built on any machine.
arm64: web
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o bin/chess-review-linux-arm64 ./cmd/chess-review

test:
	test -f web/dist/index.html || $(MAKE) web
	go vet ./...
	go test $(PKG)
	npm --prefix web run test -- --run

install: build
	sudo install -m 0755 bin/chess-review /usr/local/bin/chess-review
