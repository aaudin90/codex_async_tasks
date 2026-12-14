VERSION ?= dev
APP := codex-async-tasks
TARGET := ./cmd/$(APP)
FLAGS := -trimpath -ldflags "-X github.com/aaudin90/codex_async_tasks/internal/buildinfo.Version=$(VERSION)"
LINUX := bin/$(APP)-linux-amd64 bin/$(APP)-linux-arm64
DARWIN := bin/$(APP)-darwin-amd64 bin/$(APP)-darwin-arm64

.PHONY: check test build linux darwin release integration FORCE
check: test
	golangci-lint run ./...

test:
	go test -race ./...
	go vet ./...

build:
	go build $(FLAGS) -o bin/$(APP) $(TARGET)

linux: $(LINUX)
darwin: $(DARWIN)

bin/$(APP)-linux-%: FORCE
	CGO_ENABLED=0 GOOS=linux GOARCH=$* go build $(FLAGS) -o $@ $(TARGET)

bin/$(APP)-darwin-%: FORCE
	CGO_ENABLED=0 GOOS=darwin GOARCH=$* go build $(FLAGS) -o $@ $(TARGET)

release: linux darwin
	cd bin && shasum -a 256 $(notdir $(LINUX) $(DARWIN)) > SHA256SUMS

integration: build
	ASYNC_TASKS_TEST_BINARY="$(CURDIR)/bin/$(APP)" go test -count=1 -race ./internal/appserver
