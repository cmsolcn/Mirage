# Mirage 构建与检查入口。所有命令在仓库根目录执行。
BIN     := mirage
PKG     := github.com/cmsolcn/mirage
VERSION ?= 0.1.0-dev
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X '$(PKG)/internal/version.Version=$(VERSION)' \
	-X '$(PKG)/internal/version.Commit=$(COMMIT)' \
	-X '$(PKG)/internal/version.Date=$(DATE)'

.PHONY: all build test vet fmt lint check clean

all: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/mirage

test:
	go test ./... -count=1

vet:
	go vet ./...

fmt:
	gofmt -w .

lint:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "gofmt 未格式化文件:"; echo "$$files"; exit 1; fi
	go vet ./...

check:
	CGO_ENABLED=0 go build ./...
	go vet ./...
	go test ./... -count=1
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "gofmt 未格式化文件:"; echo "$$files"; exit 1; fi

clean:
	rm -f $(BIN)
