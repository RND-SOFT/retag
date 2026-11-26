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

# dist: кросс-сборка бинарников для поддерживаемых платформ (чистый Go, без cgo)
# и чексуммы; артефакты для релиза (GitLab Release, generic packages).
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64

dist:
	@rm -rf dist && mkdir -p dist
	@for t in $(PLATFORMS); do \
		os=$${t%/*}; arch=$${t#*/}; ext=""; \
		if [ $$os = windows ]; then ext=".exe"; fi; \
		echo "building dist/retag-$$os-$$arch$$ext"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -trimpath -ldflags "-s -w $(LDFLAGS)" -o dist/retag-$$os-$$arch$$ext ./cmd/retag; \
	done
	cd dist && sha256sum retag-* > checksums.txt

.PHONY: build release test fmt vet dist
