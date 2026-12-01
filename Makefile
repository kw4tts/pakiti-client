VERSION      ?= 3.0.5
PKGROOT      ?= pakiti-client-$(VERSION)
GOFLAGS_BUILD = -trimpath -buildvcs=false
LDFLAGS       = -s -w -X github.com/CESNET/pakiti-client/internal/version.Version=$(VERSION)

# Fully static, self-contained binaries: no cgo, so no libc or OpenSSL at runtime.
CGO_ENABLED ?= 0
export CGO_ENABLED

ARCHES ?= amd64 arm64 ppc64le s390x

GOCACHE ?= $(CURDIR)/tmp/gocache
GOPATH  ?= $(CURDIR)/tmp/gopath
export GOCACHE GOPATH

.PHONY: all build test vet fmt lint man clean dist tarball install check-version

all: build

build:
	go build $(GOFLAGS_BUILD) -ldflags '$(LDFLAGS)' -o pakiti-client .

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

# The man page is generated from internal/cli/manual.txt (replaces pod2man).
man:
	go run ./cmd/gen-man -o docs/pakiti-client.1

# Builds one static binary per architecture under dist/<goos>-<goarch>/.
dist: check-man
	@for arch in $(ARCHES); do \
		echo "==> linux/$$arch"; \
		GOOS=linux GOARCH=$$arch go build $(GOFLAGS_BUILD) -ldflags '$(LDFLAGS)' \
			-o dist/linux-$$arch/pakiti-client . || exit 1; \
		cp docs/pakiti-client.1 dist/linux-$$arch/; \
	done

# Source tarball in the shape the RPM and DEB rules expect.
tarball: check-man
	mkdir -p dist
	git archive --prefix=$(PKGROOT)/ -o dist/$(PKGROOT).tar.gz HEAD

install:
	install -D -m755 pakiti-client $(DESTDIR)/usr/bin/pakiti-client
	install -D -m644 docs/pakiti-client.1 $(DESTDIR)/usr/share/man/man1/pakiti-client.1

check-man:
	@test -f docs/pakiti-client.1 || { echo "docs/pakiti-client.1 missing: run 'make man'" >&2; exit 1; }

# Guard against the version drifting between the Go sources and the packaging.
check-version:
	@test "$(VERSION)" = "$$(sed -n 's/^var Version = "\(.*\)"/\1/p' internal/version/version.go)" \
		|| { echo "VERSION=$(VERSION) does not match internal/version/version.go" >&2; exit 1; }

clean:
	rm -rf dist tmp/gocache bin
