# pakiti-client (Perl, legacy)

This directory holds the **Perl implementation** of `pakiti-client` (v3.0.5) and its
packaging. It is kept as the behavioural reference for the Go rewrite — which is what the
repository root and [`../../README.md`](../../README.md) are about — not as the thing we
ship going forward.

Everything here is verbatim v3.0.5 — **do not "fix" it**. The Go implementation must
reproduce this code's observable output byte for byte, quirks included
(see `AGENTS_migration.md` → "Frozen behaviour").

## Contents

| File | Purpose |
|---|---|
| `pakiti-client` | The whole program + POD manual (`__END__` onwards) |
| `Makefile` | `pod2man` → `pakiti-client.1`; install to `/usr/bin`, man page to `/usr/share/man/man1` |
| `pakiti.spec` | Fedora/RHEL RPM packaging (`Version: X` placeholder — set at build time) |
| `debian/` | DEB packaging (`control`, `rules`, `changelog`, `copyright`, `compat`, `source/format`) |

## Using it as a reference oracle

Build and run the reference from here while developing the Go version:

```sh
make -C src/perl man                       # requires pod2man (perl-doc / perl)
perl -c src/perl/pakiti-client             # syntax check
src/perl/pakiti-client --input report.txt --output -   # replay a saved report
```

To capture a golden report for a fixture package database:

```sh
src/perl/pakiti-client --rpm testdata/bin/rpm --uname testdata/bin/uname \
    --host testhost --output tmp/golden/report-rpm.txt
```

Note that on non-Linux hosts (e.g. macOS) `find_system` dies with
`unknown operating system`; pass `--input`, or add fixtures for `/etc/*-release`
lookups to the testdata tree as described in `AGENTS_migration.md`.

## Packaging

`pakiti.spec` and `debian/` are left untouched so the old packages stay reproducible
from this tree. The Go rewrite has its own packaging in `../../../packaging/`.
Expect the following differences once the Go version is the default:

- `BuildArch: noarch` → per-architecture binaries (`goarch`/`goos` targets).
- `Requires: perl`, `perl-LWP-Protocol-https` → neither, for HTTP or HTTPS.
- `openssl` stays a hard `Requires` in the Go package, because `--encrypt` is a shipped
  feature rather than an optional extra; `ca-certificates` is added alongside it for TLS
  verification.
