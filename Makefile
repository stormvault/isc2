BINARY := bin/isc2
VERSION ?= 1.0.0
LDFLAGS := -s -w -X main.version=$(VERSION)
PREFIX ?= $(HOME)/.local

.PHONY: all build test lint fmt vet install clean

all: build

build:
	@mkdir -p $(dir $(BINARY))
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/isc2

test:
	go test -race -v ./...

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
	@mkdir -p $(PREFIX)/bin
	install -m 755 $(BINARY) $(PREFIX)/bin/isc2

clean:
	rm -rf bin/
