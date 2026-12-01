# Migrating `pakiti-client` from Perl to Go

Read this together with `docs/architecture.md` (package layout, package-by-package purpose).
This file is about **behaviour**: what the Perl script does, in what order, what must be
reproduced exactly, and where the Go version deliberately diverges.

- Reference implementation: **`src/perl/pakiti-client`**, Perl v3.0.5, tag `048f280`.
  It is frozen. Do not fix it — it is the oracle.
- New implementation: repository root (`main.go`, `internal/...`), module
  `github.com/CESNET/pakiti-client`.
- Status legend used below: **DONE** (implemented + tested), **PARTIAL**, **TODO**.

---

## 1. Why Go

The driver is packaging: we want self-contained, statically linked binaries for the RHEL/
CentOS/Fedora fleets the client is installed on. The Perl client cannot get there — it needs
`perl` plus `perl-LWP-Protocol-https` (or shells out to `curl`).

Rust would also get there, but not for free: a fully static musl build with a modern TLS
stack drags in C/assembly (ring, aws-lc-rs) and makes cross-compilation to `ppc64le`/`s390x`
a build-matrix project. Go with `CGO_ENABLED=0` produces a static binary per `GOARCH` with
one environment variable, and the program is 90 % "run a few commands, format text" — exactly
where Go's `os/exec` + `net/http` are least ceremony.

The one real compromise: pure-Go `net` uses its own resolver (no NSS `hosts:` modules,
no `systemd-resolved` mDNS). For a cron job POSTing to one internal collector, that is
acceptable; document it in the release notes.

---

## 2. Repository layout

```
.
├── main.go                      # entry point: flags -> pipeline (see §4)
├── sys.go                       # hostSystem: real host adapter for collect.System
├── go.mod                       # module github.com/CESNET/pakiti-client, go 1.26
├── Makefile                     # build / test / man / dist / tarball / install
├── internal/                    # all implementation packages (see docs/architecture.md)
│   ├── version/                 # Version (ldflags) + ProtocolVersion
│   ├── opts/                    # Getopt::Long + config file replacement
│   ├── cli/                     # manual.txt (single source of truth for docs)
│   ├── manpage/                 # roff renderer (pod2man replacement)
│   ├── execx/                   # command execution without a shell + Strip
│   ├── report/                  # report format + --site rewriting
│   ├── collect/                 # host/system/package orchestration
│   ├── osdetect/                # /etc/*-release probe chain
│   ├── cpu/                     # /proc/cpuinfo model name
│   ├── pkg/{rpm,deb,bsdpkg,svmon}  # package database back-ends + registry
│   ├── encrypt/                 # openssl smime wrapper
│   └── send/                    # HTTP POST
├── cmd/gen-man/                 # generates docs/pakiti-client.1
├── pak/dokuwiki/wk-helper/      # localisation: dokuwiki-compatible receiver for testing
├── packaging/rpm/               # new spec (static binary, per-arch)
├── packaging/deb/debian/        # new control/rules/changelog
├── docs/architecture.md         # package map + Perl function -> Go symbol table
├── docs/pakiti-client.1         # generated man page
├── testdata/                    # fixtures + golden reports (see testdata/README.md)
└── src/perl/                    # the frozen Perl client and its old packaging
```

---

## 3. Control flow: Perl vs Go

### 3.1 Startup (`init()` → `opts.Parse`)

| Step | Perl (`pakiti-client` lines) | Go |
|---|---|---|
| Parse argv with a spec table | `init` 466–508: `%spec`, `GetOptions` | `opts.Parse` (`internal/opts/opts.go`) — **DONE** |
| Parse config file first, re-parse argv on top | `parse` 428–460 | `opts.ParseConfig` + `merge` — **DONE** |
| Resolve command paths via hard-coded PATH | `which` 41–48 | `opts.LookPath` (`/bin /usr/bin /sbin /usr/sbin`, no `$PATH`) — **DONE** |
| `--encrypt` without openssl is fatal | 506–507 | `encrypt.Encrypter.Encrypt` returns the same error — **DONE** |
| `--help` exits **1**, `--manual` exits 0 | `pod2usage(1)` / `(exitstatus=>0)` | `main` exits 1 for help, 0 for manual — **DONE** (quirk kept) |

Getopt::Long behaviour that had to be reproduced in `opts`:

- `--name=value` and `--name value` both work for option-with-value entries;
- unique prefixes are accepted (`--dis` → `--disable-tls-checks`);
- the short aliases are exactly the ones declared in the spec: `-h`, `-?`, `-m`, `-i`,
  `-o`, `-r`, `-s` (there is no bundled-short-option support; `-hs` is not valid);
- stray positional arguments are a usage error (exit 2);
- config-file values are defaults, command line wins;
- a config heredoc (`name = <<TAG` … `TAG`) captures the lines with a trailing newline
  each, which is why an inline certificate still ends in `\n` — **DONE**, tested.

### 3.2 Main pipeline (`main()` → `run()`)

```
rndsleep ──► obtain report ──► [encrypt] ──► [output] ──► [send]
```

| Step | Perl | Go | Status |
|---|---|---|---|
| `--rndsleep N` jitter before anything | 517 | `main` (`rand.IntN(N)` seconds) | DONE |
| `--input -` reads stdin, else file | 518–524 | `obtain` in `main.go` | DONE |
| `--input` + `--site` rewrites header | 525–553 | `report.OverrideSite` | DONE (bug fixed, §5.4) |
| Otherwise collect + format | 554–561 | `collect.Build` | **PARTIAL** (host DONE, rest TODO) |
| `--encrypt` | 563–564 | `encrypt.Encrypter` | **TODO** |
| `--output` defaults to `-` only when no `--url` | 565 | `run` in `main.go` | DONE |
| `--url` sends | 577–578 | `send.Send` | DONE |

### 3.3 Collection (`find_*` → `internal/collect`)

| Perl function | Lines | Go | Must reproduce |
|---|---|---|---|
| `find_host` | 140–164 | `collect.Host` | `--host`; `hostname --fqdn`; `hostname --long`; `uname -n`; else die "unknown host name" — **DONE** |
| `find_system` kernel/arch | 175–178 | `collect.SystemFacts` | `uname -r`, `uname -m` | **TODO** |
| `find_system` CPU | 179–181 | `cpu.Model` | `grep "model name" /proc/cpuinfo \| sort -u \| awk -F ":" '{print$2}'`, then `Strip` — **PARTIAL** (parser written, not wired) |
| `find_system` OS | 182–231 | `osdetect.Detect` | probe order in §5.6 — **PARTIAL** (redhat/fedora only) |
| `find_packages` | 237–320 | `collect.Packages` → `pkg.Select` | selection order §5.5 — **PARTIAL** (selection DONE, back-ends TODO) |
| `format_report` | 326–341 | `report.Render` | exact byte layout — **DONE**, tested |

### 3.4 Encryption and sending

| Perl | Lines | Go | Notes |
|---|---|---|---|
| `encrypt_report` | 347–368 | `encrypt.Encrypter` | Report and cert go through temp files in Perl; Go pipes the report on stdin and materialises an inline PEM cert in a private temp dir. Same `openssl smime` argv. **TODO** |
| `https` curl branch | 374–388 | — | Deleted. One transport only. |
| `https` LWP branch | 389–402 | `send.Send` | 2xx = success, body relayed. **DONE**, tested with a fake transport |
| `send_report` URL building | 405–422 | `send.BuildURL` | `?mode=…&protocol=5`, `--no-protocol-version` drops it. **DONE**, tested |

---

## 4. Frozen behaviour (the compatibility contract)

Anything here must match the Perl output byte for byte; there are tests for the parts that
are already implemented, and golden files will cover the rest.

1. **Header layout.** `#\n`, then `<name>: <value>\n` lines sorted by name, then `#\n`,
   then package lines, then `#\n`. The package block is omitted entirely when empty.
2. **Header fields.** `version` is always `1` for newly collected reports. `site` and `tag`
   are only written when given. Keys are otherwise whatever was detected (see §3.3).
3. **Values are stripped.** `strip()` trims, collapses whitespace to one space, and drops
   everything outside printable ASCII. Reproduced by `execx.Strip` and applied at the same
   points (host, site, tag, os-release, SuSE line, cpu).
4. **rpm lines**: `<NAME>\t<EPOCH>:<VERSION>-<RELEASE>\t<ARCH>`, `(none)` epoch → `0`,
   lines whose name is `gpg-pubkey` are dropped, output sorted.
5. **dpkg lines**: only `install ok installed`; the `Status=` prefix is stripped; sorted.
6. **pkg lines**: description dropped, first `-<digit>` becomes `\t<digit>`, machine arch
   appended as third column; sorted.
7. **svmon body**: every `svmon -p` line wrapped as `[line]`, the block wrapped in `{`/`}`,
   no sort, `packager: svmon`.
8. **Query string**: `protocol=5` unless `--no-protocol-version`; `mode=<mode>` only when
   `--mode` is given. With LWP, URI.pm percent-encoded the values (verified: `mode=a b` →
   `mode=a%20b`). The curl path did not. **Go follows the LWP/URI behaviour**, which is the
   one servers have actually seen from the default install.
9. **Exit codes**: `0` success; `1` fatal error (including `--help`); `2` bad usage.
10. **`--output` semantics**: `--output` absent and `--url` absent → stdout; both present →
    file plus POST; `-` means stdout; `--input -` means stdin.
11. **`--site` rewriting of `--input` reports** replaces every matching site line in the
    first block and inserts one before the closing separator when there is none (see §5.4
    for the one divergence).
12. **`--disable-tls-checks`** means "do not verify the server certificate", nothing else.

> **Output streams (revised).** The Perl client wrote the HTTP response body and its
> `report successfully sent` / `printed` / `written` notices to **STDERR**, and only when
> STDERR was a terminal. The Go client writes both to **stdout**, unconditionally — see §6,
> divergence 10. Treat this as a contract change, not a port: anything that captured the
> Perl client's stdout will now also receive the confirmation line.

---

## 5. Known bugs in the Perl client and how the Go version handles them

### 5.1 Two different success criteria

Perl line 385 (`curl`): `($response =~ /OK$/) or die`. Perl line 398 (LWP):
`$response->is_success`. A 200 whose body does not end in `OK` succeeded through LWP and
failed through curl; a body ending in `OK` with a 500 status succeeded through curl.

**Go:** a single rule, 2xx = success, in `send.Send`. Tested with a 200 body
`"report accepted"` and a 400 carrying an explanatory body.

### 5.2 The report travels as a shell argument

Perl line 380–382: `` `curl -sq -X POST $url -d "$report"` ``. Configuration values are also
interpolated into shell strings in `find_packages`.

**Go:** `execx` never invokes a shell and rejects bare command names (no `$PATH` lookup);
the report is the HTTP request body via `send.Send`. The `curl` fallback is gone entirely, so
`ARG_MAX` and quoting hazards disappear with it.

### 5.3 Error messages lose the cause

Perl line 385: `die("Error: ".$ec)` — curl's stderr is discarded.

**Go:** `execx.Error` carries stderr and exit status; `send.Send` reports the status line and
relays the server's body, which the manual says explains processing errors.

### 5.4 `--site` override misses indented header lines

Perl 541–548: `split /:/, $line` then `$header[0] eq "site"`. A header line with leading
whitespace (`  site: x`) is not recognised as a site line.

**Go:** `report.OverrideSite` compares the trimmed key. This is a deliberate divergence: the
line is replaced instead of left behind, so no duplicate `site` field can be written. Tested.

### 5.5 `--debug` does not exist

`src/perl/debian/changelog` 3.0.2 claims `--debug` was added; there is no such option.
**Go:** not implemented. Fix the changelog entry when the Perl tree is retired.

### 5.6 OS detection depends on the shell and on GNU awk

`find_system` uses an `awk -F` pipeline that assumes GNU awk, and depends on `grep`/`sort`
being installed. **Go:** `cpu.Model` parses `/proc/cpuinfo` in-process; `osdetect` reads
files directly. Probe order to preserve:

```
/etc/redhat-release → /etc/fedora-release → /etc/os-release → /etc/SuSE-release
→ /etc/freebsd-update.conf → /etc/mygate → lsb_release -i / -r
```

`/etc/os-release` handling: delete every `"`, split each line on the first `=`, use `NAME`
and `VERSION_ID`, output `"<NAME> <VERSION_ID>"`.

### 5.8 Status notices went to STDERR, and only on a terminal

Perl 387 and 400: `print(STDERR "report successfully sent\n") if -t STDERR;` — the
confirmation was a terminal-only debug aid on stderr, gated on `-t`, so under cron it was
silently dropped while the response body (also on stderr) stayed. `main()` 569–574 did the
same for `report successfully printed` / `written`.

**Go:** the response body *and* the status notice go to **stdout**, unconditionally, with the
notice on its own line (a non-newline-terminated server body is followed by one). stderr is
reserved for errors. Rationale: the notice is not an error, `-t` is not a sensible gate for
an unattended cron job, and splitting the two across streams makes them interleave wrongly
when both are redirected to the same file. Covered by `TestRunStatusLinesGoToStdout` in
`main_test.go`, which asserts stderr is empty on every success path.

---

## 6. Deliberate divergences (keep this list short and explicit)

| # | Perl | Go | Why |
|---|---|---|---|
| 1 | curl fallback when LWP is missing | Always `net/http` | One code path; static binary needs no TLS library |
| 2 | 2xx *or* body ending in `OK`, depending on transport | 2xx | Servers are queried by LWP in practice |
| 3 | Query values percent-encoded only on the LWP path | Always encoded | URI.pm behaviour is the correct HTTP one |
| 4 | `--site` misses indented `site:` lines | Trims the key | Bug |
| 5 | Commands interpolated into `/bin/sh` | argv only | Injection + ARG_MAX |
| 6 | `Error: <exit code>` | stderr + server body | Diagnosability |
| 7 | Temp files for report/cert | Report on stdin; cert temp file only when inline | Same openssl output, fewer moving parts |
| 8 | `noarch` package | per-arch static binary | The whole point of the rewrite |
| 9 | `--help` prints POD synopsis to stdout | Same text, same exit 1 | Compatibility shim; revisit in a major version |
| 10 | Response body and notices on **stderr**, notices only when `-t STDERR` | Both on **stdout**, always; stderr only for errors | Notices are not errors; the `-t` gate is meaningless under cron; keeps the two streams from interleaving (§5.8) |

---

## 7. Work plan

Ordered so each step is independently testable.

1. **Golden fixtures** (blocking everything else). On a Linux box with perl:
   `testdata/generate-golden.sh`, commit `testdata/golden/`. Fill `testdata/bin/` with fake
   `rpm`/`dpkg-query`/`pkg`/`svmon`/`uname`/`hostname` scripts printing canned output.
2. **`pkg` back-ends** (`rpm`, `deb`, `bsdpkg`, `svmon`): implement `Packages()` from the
   rules in §4.4–4.7, unit-test the parsing with literal command output, then golden-test.
3. **`collect.SystemFacts` + `osdetect.Detect` + `cpu.Model` wiring**: unit-test `osdetect`
   with `testdata/release/*` and `cpu` with a `/proc/cpuinfo` sample.
4. **`encrypt.Encrypter.Encrypt`**: pipe report on stdin, cert file for inline PEM, compare
   against the Perl output for the same key (it is deterministic for a fixed cert only if the
   SMIME RNG is fixed — otherwise compare by decrypting both and comparing plaintext).
5. **`send` hardening**: `InsecureSkipVerify` for `--disable-tls-checks`, `CheckRedirect`
   that keeps POST across 301/302/307/308, timeouts.
6. **End-to-end test** against `pak/dokuwiki/wk-helper` (start it in-process with
   `httptest`-free code, or on loopback where sandbox permits) — report round-trip,
   including a multi-megabyte body to prove the ARG_MAX fix.
7. **Packaging**: `make dist` for `amd64 arm64 ppc64le s390x`, RPM/DEB build in CI,
   `check-version` in the package build.
8. **Cutover**: publish the Go package under the same name with a `Conflicts:`/`Obsoletes:`
   on the Perl package; keep `src/perl/` for one release as the rollback path.

Definition of done: `make test` green, golden reports byte-identical, RPM/DEB install on a
clean `fedora:latest` and `ubi9` container with only `openssl` installed.
