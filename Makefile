BINARY := bin/isc2
DIST_DIR := dist
VERSION ?= 1.0.0
LDFLAGS := -s -w -X main.version=$(VERSION)
PREFIX ?= $(HOME)/.local
BUILD_CGO ?= 0
CROSS_TARGETS := darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/amd64

.PHONY: all build build-all cross-check test lint fmt vet install clean

all: build

build:
	@mkdir -p "$(dir $(BINARY))"
	CGO_ENABLED=$(BUILD_CGO) go build -ldflags "$(LDFLAGS)" -o "$(BINARY)" ./cmd/isc2

cross-check:
	@for pair in $(CROSS_TARGETS); do \
		goos=$${pair%/*}; goarch=$${pair#*/}; \
		echo "Checking $$goos/$$goarch..."; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go vet ./... || exit 1; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build -o /dev/null ./cmd/isc2 || exit 1; \
	done

build-all:
	@mkdir -p "$(DIST_DIR)"
	@for pair in $(CROSS_TARGETS); do \
		goos=$${pair%/*}; goarch=$${pair#*/}; \
		ext=""; \
		if [ "$$goos" = "windows" ]; then ext=".exe"; fi; \
		out="$(DIST_DIR)/isc2-$$goos-$$goarch$$ext"; \
		echo "Building $$out..."; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build -ldflags "$(LDFLAGS)" -o "$$out" ./cmd/isc2 || exit 1; \
	done

test:
	go test -race -count=1 -v ./...

vet:
	go vet ./...

fmt:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted Go files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

lint: fmt vet

install: build
	@mkdir -p "$(PREFIX)/bin"
	install -m 755 "$(BINARY)" "$(PREFIX)/bin/isc2"
	@case ":$$PATH:" in \
		*":$(PREFIX)/bin:"*) ;; \
		*) echo "Note: add $(PREFIX)/bin to your PATH to run 'isc2' from any directory." ;; \
	esac

clean:
	rm -rf bin/ "$(DIST_DIR)/"
