VERSION      ?= 3.0.5
PKGROOT      ?= pakiti-client-$(VERSION)
GOFLAGS_BUILD = -trimpath -buildvcs=false
LDFLAGS       = -s -w

# Fully static, self-contained binaries: no cgo, so no libc or OpenSSL at runtime. The
# version is NOT injected with -ldflags: internal/version/version.go is the single source
# of truth, and `check-version` keeps the spec, changelog and $(VERSION) in step with it.
CGO_ENABLED ?= 0
export CGO_ENABLED

ARCHES ?= amd64 arm64 ppc64le s390x

GOCACHE ?= $(CURDIR)/tmp/gocache
GOPATH  ?= $(CURDIR)/tmp/gopath
export GOCACHE GOPATH

.PHONY: all build test vet fmt lint man clean dist tarball install check-man check-version \
        golden e2e e2e-roomy stage-deb stage-rpm

all: build

build:
	go build $(GOFLAGS_BUILD) -ldflags '$(LDFLAGS)' -o pakiti-client .

test:
	go test ./...

# Regenerate testdata/golden/ from the frozen Perl client (needs perl, runs anywhere).
golden:
	testdata/generate-golden.sh

# End-to-end: collection -> format -> encrypt -> output -> HTTP send, against the local
# wk-helper. Part 1 needs no listener and always runs; part 2 needs a loopback listener and
# skips where the sandbox forbids one.
e2e:
	go test -count=1 -v -run 'TestEndToEnd' .

# Same, with the network policy a real host has. Run this in CI: `go test` inside a
# restrictive sandbox silently skips the HTTP half.
e2e-roomy:
	go test -count=1 -v -run 'TestEndToEnd' -args -roomy-e2e

vet:
	go vet ./...

fmt:
	gofmt -l -w .

# The man page is generated from internal/cli/manual.txt (replaces pod2man).
man:
	go run ./cmd/gen-man -o docs/pakiti-client.1

# Builds one static binary per architecture under dist/<goos>-<goarch>/.
dist: check-version check-man
	@for arch in $(ARCHES); do \
		echo "==> linux/$$arch"; \
		GOOS=linux GOARCH=$$arch go build $(GOFLAGS_BUILD) -ldflags '$(LDFLAGS)' \
			-o dist/linux-$$arch/pakiti-client . || exit 1; \
		cp docs/pakiti-client.1 dist/linux-$$arch/; \
	done

# Source tarball in the shape the RPM and DEB rules expect. src/perl/ is pruned by
# .gitattributes (export-ignore), so a package build never needs perl present.
tarball: check-version check-man
	mkdir -p dist
	git archive --prefix=$(PKGROOT)/ -o dist/$(PKGROOT).tar.gz HEAD

install:
	install -D -m0755 pakiti-client $(DESTDIR)/usr/bin/pakiti-client
	install -D -m0644 docs/pakiti-client.1 $(DESTDIR)/usr/share/man/man1/pakiti-client.1

check-man:
	@test -f docs/pakiti-client.1 || { echo "docs/pakiti-client.1 missing: run 'make man'" >&2; exit 1; }

# Guard against the version drifting between the Go sources and the packaging. The parsing
# lives in internal/version (and runs under `go test`), so this target only fails the build.
check-version:
	@go run ./cmd/check-version

# Lay out the packaging tree the way rpmbuild/dpkg-buildpackage expect it, from the tarball.
# Both packaging/ trees are rooted at packaging/<flavour>/, so skip the other one.
stage-rpm: tarball
	rm -rf dist/rpmbuild
	mkdir -p dist/rpmbuild/SOURCES
	cp dist/$(PKGROOT).tar.gz dist/rpmbuild/SOURCES/
	rpmbuild --define "_topdir $(CURDIR)/dist/rpmbuild" -ba packaging/rpm/pakiti-client.spec

stage-deb: tarball
	rm -rf dist/deb
	mkdir -p dist/deb
	tar -C dist/deb -xf dist/$(PKGROOT).tar.gz
	cp -a packaging/deb/debian dist/deb/$(PKGROOT)/
	cd dist/deb/$(PKGROOT) && dpkg-buildpackage -us -uc -b

clean:
	rm -rf dist tmp/gocache bin
