GO             := go
GOLINT         := golangci-lint
MAINMODULE     := fex
GOOS           := $(shell go env GOOS)
GIT_TAG_NAME   ?= $(shell git describe --abbrev=1 --tags 2>/dev/null || git describe --always)
SHORT_TAG_NAME ?= $(shell git describe --abbrev=0 --tags 2>/dev/null | sed -rn 's/([0-9]+(.[0-9]+){2}).*/\1/p')
BRANCH_NAME    ?= $(shell git rev-parse --abbrev-ref HEAD)
BUILDDATE      ?= $(shell date '+%Y-%m-%d')
TARGET_DIR     ?= ./bin
TEST_TIMEOUT   ?= 900s
BUILD_VERSION  ?= 0.0.0
BINARY_EXT     := ""

ifeq ($(BUILD_VERSION), 0.0.0)
	ifneq ($(SHORT_TAG_NAME),)
		BUILD_VERSION = $(SHORT_TAG_NAME)
	else 
	  BUILD_VERSION = 1.0.0
	endif
endif

ifeq ($(GOOS),windows)
	BINARY_EXT = ".exe"
endif

LDFLAGS := -s -w -X main.version=$(BUILD_VERSION) -X main.buildDate=$(BUILDDATE)
VENDOR := vendor/modules.txt

default: build

.PHONY: clean
clean:
	$(GO) clean -i ./...
	rm -rf vendor 2>/dev/null
	rm -f $(TARGET_DIR)/*$(BINARY_EXT) 2>/dev/null

.PHONY: install-tools
install-tools:
	$(GO) install golang.org/x/tools/cmd/godoc@latest
	$(GO) install github.com/go-delve/delve/cmd/dlv@latest
	$(GO) install github.com/go-critic/go-critic/cmd/gocritic@latest
	$(GO) install golang.org/x/tools/cmd/deadcode@latest
	$(GO) install github.com/chmouel/go-better-html-coverage@latest
	curl -sSfL https://golangci-lint.run/install.sh | \
		sh -s -- -b $$(go env GOPATH)/bin latest

$(VENDOR):
	$(GO) mod vendor

.PHONY: build
build: $(VENDOR)
	echo "Building ..."; \
	$(GO) build -ldflags '$(LDFLAGS)' -o "$(TARGET_DIR)/$(MAINMODULE)$(BINARY_EXT)" ".";

.PHONY: build-centos
build-centos:
	rm -rf $(TARGET_DIR)/centos 2>/dev/null
	docker build \
    --network host \
    --tag "fex-build-centos" \
    --build-arg="BUILD_VERSION=$(BUILD_VERSION)" \
    --file "docker/centos/Dockerfile" .
	docker create --name="container-fex-build-centos" "fex-build-centos" bash
	docker cp "container-fex-build-centos:/work/runtime/bin/." "$(TARGET_DIR)/centos"
	docker rm -f container-fex-build-centos

.PHONY: build-ubuntu
build-ubuntu:
	rm -rf $(TARGET_DIR)/ubuntu 2>/dev/null
	docker build \
    --network host \
    --tag "fex-build-ubuntu" \
    --build-arg="BUILD_VERSION=$(BUILD_VERSION)" \
    --file "docker/ubuntu/Dockerfile" .
	docker create --name="container-fex-build-ubuntu" "fex-build-ubuntu" bash
	docker cp "container-fex-build-ubuntu:/work/runtime/bin/." "$(TARGET_DIR)/ubuntu"
	docker rm -f container-fex-build-ubuntu

.PHONY: build-alpine
build-alpine:
	rm -rf $(TARGET_DIR)/alpine 2>/dev/null
	docker build \
    --network host \
    --tag "fex-build-alpine" \
    --build-arg="BUILD_VERSION=$(BUILD_VERSION)" \
    --file "docker/alpine/Dockerfile" .
	docker create --name="container-fex-build-alpine" "fex-build-alpine" bash
	docker cp "container-fex-build-alpine:/work/runtime/bin/." "$(TARGET_DIR)/alpine"
	docker rm -f container-fex-build-alpine

.PHONY: lint
lint: $(VENDOR)
	mkdir -p ./tmp 2>/dev/null
	$(GOLINT) run \
	  --allow-parallel-runners \
		--output.text.path=stdout \
		--output.checkstyle.path=./tmp/lintreport.xml \
		--output.html.path=./tmp/lintreport.html \
		--show-stats=true \
		./...

.PHONY: test
test: $(VENDOR)
	$(GO) test \
		-timeout $(TEST_TIMEOUT) \
		./...

.PHONY: test-short
test-short: $(VENDOR)
	$(GO) test \
		-short \
		-timeout $(TEST_TIMEOUT) \
		./...

.PHONY: test-cover
test-cover: $(VENDOR)
	mkdir -p ./tmp 2>/dev/null
	$(GO) clean -testcache
	$(GO) test \
		-timeout $(TEST_TIMEOUT) \
		-coverprofile ./tmp/coverage.out \
		-covermode=count \
		-json \
		./... 1>./tmp/report.json
	go-better-html-coverage -n \
		-profile ./tmp/coverage.out \
		-o ./tmp/coverage.html

.PHONY: critic
critic: $(VENDOR)
	gocritic check \
		-enableAll \
		-disable=#experimental,whyNoLint,importShadow \
		./...

.PHONY: deadcode
deadcode: $(VENDOR)
	deadcode -test ./...

.PHONY: doc
doc: $(VENDOR)
	godoc -http=:8085 -index

.PHONY: print-%
print-%:
	@echo '$($*)'
