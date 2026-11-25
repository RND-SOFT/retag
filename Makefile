# Версия НЕ передаётся ldflags — только метаданные (см. гайд VERSIONING).
# Приоритет: переменная окружения → shell-команда → "unknown".
GIT_COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null || echo "unknown")
BUILD_TIME ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
GOVERSION  := $(shell go env GOVERSION 2>/dev/null || echo "unknown")

LDFLAGS := \
	-X github.com/RnD-Soft/retag/internal/version.GitCommit=$(GIT_COMMIT) \
	-X github.com/RnD-Soft/retag/internal/version.BuildTime=$(BUILD_TIME) \
	-X github.com/RnD-Soft/retag/internal/version.GoVersion=$(GOVERSION)

# build: отладочная сборка — оптимизации и инлайнинг выключены (dlv).
build:
	go build -gcflags="all=-N -l" -ldflags "$(LDFLAGS)" -o bin/retag ./cmd/retag

# release: оптимизированная сборка без отладочной информации, воспроизводимая (-trimpath).
release:
	go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o bin/retag ./cmd/retag

test:
	go test ./...

fmt:
	gofmt -l -w cmd internal

vet:
	go vet ./...

.PHONY: build release test fmt vet
