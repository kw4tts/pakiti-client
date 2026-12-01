# Go architecture

Companion to `AGENTS_migration.md` (behaviour) and `src/perl/README.md` (the oracle).

## Principle: dependencies point inwards

```
main.go ──► internal/collect ──► internal/pkg ──► internal/pkg/{rpm,deb,bsdpkg,svmon}
   │              │                    │
   │              ├──► internal/report  │
   │              ├──► internal/osdetect┘ (also internal/cpu)
   ├──► internal/opts ──► internal/cli (manual text)
   ├──► internal/encrypt ──► internal/execx
   └──► internal/send ──► internal/version
```

- `internal/report` is pure data formatting; it imports nothing from the rest and is fully
  unit-testable.
- Every package that talks to the host does so through a one-method interface
  (`collect.System`, `pkg.Runner`, `send.Options.Client`), so tests substitute fakes without
  touching the filesystem, `$PATH` or the network.
- Nothing outside `internal/execx` runs a subprocess, and nothing at all runs a shell.

## Packages

| Package | Replaces | Responsibility |
|---|---|---|
| `main` | `main()` 514–586 | pipeline: input → encrypt → output → send; exit codes |
| `main`/`hostSystem` (`sys.go`) | `output`, `output1`, `read_file` | real-host adapter for `collect.System` |
| `internal/version` | `use constant PROTOCOL_VERSION` | `Version` (ldflags) and `ProtocolVersion` ("5") |
| `internal/opts` | `Getopt::Long`, `Pod::Usage`, `parse`, `which` | argv + config file → `Options`; unique-prefix matching; alias table; hard-coded PATH lookup |
| `internal/cli` | POD (`__END__`) | `manual.txt` (source of truth) + short usage text |
| `internal/manpage` | `pod2man` in `Makefile` | renders `manual.txt` to roff; used by `cmd/gen-man` |
| `internal/execx` | `qx()`, `strip`, `write_file` | argv-only command execution, stderr-carrying errors, `Strip` |
| `internal/report` | `format_report`, `--site` rewrite | report struct, `Render`, `OverrideSite` |
| `internal/collect` | `find_host`, `find_system`, `find_packages` | orchestration into a `report.Report`; `Host` done, rest scaffolded |
| `internal/osdetect` | OS probe chain | `/etc/*-release` + `lsb_release` → `system` field |
| `internal/cpu` | `grep`/`sort`/`awk` pipeline | `/proc/cpuinfo` model name |
| `internal/pkg` | branches of `find_packages` | `Packager` interface, `Runner`, registry, selection with fall-through |
| `internal/pkg/rpm`, `deb`, `bsdpkg`, `svmon` | ditto | one back-end each; registers itself from `init()` |
| `internal/encrypt` | `encrypt_report` | `openssl smime … -outform DER`, report on stdin |
| `internal/send` | `https`, `send_report` | URL building, single POST path, 2xx rule |
| `cmd/gen-man` | `make man` | writes `docs/pakiti-client.1` |
| `pak/dokuwiki/wk-helper` | — | dokuwiki-style receiver used to test the send path locally |

### Why `pkg` uses registration instead of importing its back-ends

`internal/pkg` defines `Runner` and `Packager`; the four back-ends need those types, so
`pkg` cannot import them (import cycle). Each back-end calls `pkg.Register("rpm", NewRPM)`
from `init()`, and `internal/collect/backends.go` blank-imports all four so that importing
`collect` is enough to make selection work. Selection order lives in `pkg.order` and must
stay `rpm → dpkg-query → pkg` (svmon only when `--svmonreport`).

## Interfaces

```go
type collect.System interface {
	Run(path string, args ...string) ([]byte, error)
	ReadFile(path string) ([]byte, error)
}

type pkg.Runner interface {
	Run(path string, args ...string) (stdout, stderr []byte, err error)
}

type pkg.Packager interface {
	Name() string
	Packages() ([]string, error)   // pkg.ErrNotWorking => try the next candidate
}
```

`osdetect` and `cpu` take their inputs as `[]byte`/`func` arguments rather than a
`System`, because they have no subprocess needs and are pure once the file contents are
supplied.

## Tests

- `internal/opts`: flag forms, abbreviations, aliases, usage exit codes, config layering,
  heredoc handling, `LookPathIn`.
- `internal/execx`: `Strip` table, bare-name refusal, stderr/exit-status propagation, stdin.
- `internal/report`: `Render` byte layout, empty package block, `OverrideSite` (replace,
  insert, indented key, idempotence).
- `internal/send`: `BuildURL` table, 2xx acceptance without an `OK` suffix, 4xx error relaying
  the body, transport errors. These use a `roundTripFunc` instead of `httptest.NewServer`
  because some build sandboxes forbid loopback listeners; `TestLoopbackGuard` skips rather
  than panicking when that is the case.
- Planned: golden reports (`testdata/golden/`), `osdetect` against `testdata/release/`,
  back-end parsing, end-to-end via `wk-helper`.

## Build

```
make build   # static binary, CGO_ENABLED=0, version from VERSION
make test    # go test ./...
make man     # docs/pakiti-client.1
make dist    # dist/linux-<arch>/pakiti-client for amd64 arm64 ppc64le s390x
```

`GOCACHE`/`GOPATH` default to `./tmp/...` so builds work in sandboxes that block `$HOME`.
