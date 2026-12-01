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
| `internal/version` | `use constant PROTOCOL_VERSION` | `Version` (source of truth) and `ProtocolVersion` ("5"); `CheckRelease` is the `check-version` guard |
| `internal/opts` | `Getopt::Long`, `Pod::Usage`, `parse`, `which` | argv + config file → `Options`; unique-prefix matching; alias table; hard-coded PATH lookup |
| `internal/cli` | POD (`__END__`) | `manual.txt` (source of truth) + short usage text |
| `internal/manpage` | `pod2man` in `src/perl/Makefile` | renders `manual.txt` to roff; used by `cmd/gen-man` |
| `internal/execx` | `qx()`, `strip`, `write_file` | argv-only command execution, stderr-carrying errors, `Strip` |
| `internal/report` | `format_report`, `--site` rewrite | report struct, `Render`, `OverrideSite` |
| `internal/collect` | `find_host`, `find_system`, `find_packages` | orchestration into a `report.Report`; all facts implemented |
| `internal/osdetect` | OS probe chain | `/etc/*-release` + `lsb_release` → `system` field |
| `internal/cpu` | `grep`/`sort`/`awk` pipeline | `/proc/cpuinfo` model name, parsed in-process |
| `internal/pkg` | branches of `find_packages` | `Packager` interface, `Runner`, registry, selection with fall-through |
| `internal/pkg/rpm`, `deb`, `bsdpkg`, `svmon` | ditto | one back-end each; registers itself from `init()` |
| `internal/encrypt` | `encrypt_report` | `openssl smime … -outform DER`, report on stdin |
| `internal/send` | `https`, `send_report` | URL building, single POST path, 2xx rule |
| `cmd/gen-man` | `make man` | writes `docs/pakiti-client.1` (needs only Go, not `pod2man`) |
| `cmd/check-version` | — | fails when the spec, changelog or `VERSION` disagree with `version.Version` |
| `internal/wkhelper` | — | dokuwiki-style receiver used by `e2e_test.go` and `cmd/wk-helper` |
| `cmd/wk-helper` | — | runs `internal/wkhelper` for manual testing |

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
	RunWithStderr(path string, args ...string) (stdout, stderr []byte, err error)
	ReadFile(path string) ([]byte, error)
}

type pkg.Runner interface {
	RunWithStderr(path string, args ...string) (stdout, stderr []byte, err error)
}

type pkg.Packager interface {
	Name() string
	Packages() (string, error) // the block body between the "#" separators
}

type pkg.Arch interface {
	SetArch(arch string) // only pkg; called by pkg.Select before Packages
}
```

`Packages` returns a **body string**, not a slice, because the legacy `$data->{packages}`
was a single concatenated string and two back-ends (pkg, svmon) embed newlines inside their
lines. `report.Render` writes the body verbatim.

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
  the transport errors; `DefaultClient` TLS-skip and the redirect hook. These use a
  `roundTripFunc` instead of `httptest.NewServer` because some build sandboxes forbid
  loopback listeners; `TestLoopbackGuard` skips rather than panicking when that is the case.
- `e2e_test.go` (root): builds the real binary and drives it against `internal/wkhelper` over
  loopback — collection, disk output, `--encrypt` round-tripped through real `openssl`, POST
  with an 8 MiB body, a 307 that keeps its body, and a 400 that must surface the server's
  explanation. The HTTP cases skip where loopback is forbidden, unless run with `-roomy-e2e`.
- `internal/pkg/*`: one test file per back-end, each comparing against the corresponding
  `testdata/golden/packages-*.txt` produced by the frozen Perl client, plus parser edge cases.
- `internal/collect`: `Build` against a fake host for rpm, the rpm→dpkg fall-through, svmon,
  unknown host/OS; `golden_test.go` compares the rendered block with the Perl goldens.
- `internal/osdetect`: the full probe order against `testdata/release/*`, `lsb_release`
  shapes, `os-release` quoting/splitting quirks.
- `internal/cpu`, `internal/encrypt`: `/proc/cpuinfo` parsing; invocation, inline-cert temp
  file, `IsPath`, and the missing-openssl error (a fake `openssl` script stands in for the
  real one).

## Build and release

```
make build        # static binary, CGO_ENABLED=0
make test         # go test ./...  (includes the Perl-derived goldens and the version guard)
make man          # docs/pakiti-client.1 (generated, not committed)
make e2e          # end-to-end; the HTTP half skips without loopback
make e2e-roomy    # same, but a missing loopback listener is a failure (what CI runs)
make dist         # dist/linux-<arch>/pakiti-client for amd64 arm64 ppc64le s390x
make check-version
make stage-rpm    # tarball -> rpmbuild
make stage-deb    # tarball -> dpkg-buildpackage
```

The version lives in exactly one place, `internal/version/version.go`. Nothing injects it
with `-ldflags`, so `go build` without any linker flags produces the right `version:` field;
`CheckRelease` (called by `cmd/check-version` and by `TestReleaseVersionsMatchGo`) compares
it with the RPM spec, the DEB changelog and the `Makefile` default.

`GOCACHE`/`GOPATH` default to `./tmp/...` so builds work in sandboxes that block `$HOME`.
The release tarball comes from `git archive`, pruned by `.gitattributes` (export-ignore):
`src/perl/` and the agent docs are excluded, `testdata/` is kept because `%check` runs the
tests.
