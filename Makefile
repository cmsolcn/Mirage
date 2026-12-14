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

.PHONY: all build test vet fmt lint check clean web-deps web-build web-check

all: build

build-xray: $(shell find cmd internal -name '*.go')
	CGO_ENABLED=0 go build -tags xray -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/mirage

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

# ---- 阶段二：前端构建与体积门禁（design §16.4） ----
web-deps:
	cd web && npm ci --no-audit --no-fund

web-build:
	cd web && (test -d node_modules || npm ci --no-audit --no-fund)
	cd web && npm run build
	mkdir -p internal/panel/webui/dist
	find internal/panel/webui/dist -mindepth 1 ! -name .keep -exec rm -rf {} +
	cp -a web/dist/. internal/panel/webui/dist/

# 性能/内存预算验证（P7）：mock 内核 5k 连接 + 10s 负载；加 SOAK=秒数 可跑 soak
perf: build
	bash scripts/perf.sh --connections 5000 --duration 10 $(if $(SOAK),--soak $(SOAK))

web-check: web-build
	node web/scripts/check-budgets.mjs
