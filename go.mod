// Pakiti client, in Go.
//
// This module is the Go rewrite of the original Perl pakiti-client, which is preserved
// verbatim in src/perl/ as the behavioural reference. See README.md for the user-facing
// view, AGENTS_migration.md for the compatibility contract and docs/architecture.md for
// the package layout.
//
// The binaries are built with CGO_ENABLED=0 and are fully static: the point of the rewrite
// is that a monitored host needs neither Perl nor a shared TLS library.
module github.com/CESNET/pakiti-client

go 1.22
