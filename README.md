# pakiti-client

Report the list of installed packages (and some machine facts) to a central
[Pakiti](https://github.com/CESNET/pakiti3) collecting server.

> **This is a Go rewrite.** The client used to be a single Perl script; it is now a Go
> program, and the Perl implementation is kept in [`src/perl/`](src/perl/) only as the
> behavioural reference and a one-release rollback path. The rewrite keeps the command
> line, the report format and the HTTP protocol byte-compatible, so an existing
> `--config` file and an existing server keep working unchanged. The differences that
> are deliberate are listed under [Differences from the Perl client](#differences-from-the-perl-client).
>
> See [`AGENTS_migration.md`](AGENTS_migration.md) for the full behaviour contract and
> [`docs/architecture.md`](docs/architecture.md) for the code layout.

Why it was rewritten: the binary is now **fully static and self-contained**
(`CGO_ENABLED=0`), so it needs no Perl interpreter, no `perl-LWP-Protocol-https`, no libc
and no OpenSSL library at runtime. One binary per architecture, drop-in on any Linux.

## Install

Distribution packages are built from [`packaging/`](packaging/):

```sh
sudo dnf install ./pakiti-client-*.rpm          # Fedora / RHEL
sudo apt install ./pakiti-client_*.deb           # Debian / Ubuntu
```

Or build from source (needs Go 1.22 or newer, and nothing else):

```sh
make build          # ./pakiti-client, static, version from internal/version/version.go
sudo make install   # /usr/bin/pakiti-client + man page
```

Prebuilt static binaries for `linux/amd64`, `linux/arm64`, `linux/ppc64le` and
`linux/s390x` are attached to each release.

### Runtime requirements

| Need | Package | When |
|---|---|---|
| `/usr/bin/openssl` | `openssl` | only for `--encrypt` (S/MIME) |
| a CA bundle (`/etc/pki/tls/certs/ca-bundle.crt` or `/etc/ssl/certs`) | `ca-certificates` | HTTPS server certificate verification |
| a package manager (`rpm`, `dpkg-query`, `pkg`) | already present | always, to list packages |

Nothing else — in particular no Perl.

## Usage

```sh
pakiti-client --url https://pakiti.example.org/receiver --config /etc/pakiti-client.cfg
```

The recommended deployment is a daily cron job with a randomised start time:

```cron
# /etc/cron.d/pakiti-client
MAILTO=somebody@some.where
17 3 * * * nobody pakiti-client --rndsleep 7200 --config /etc/pakiti-client.cfg
```

`--rndsleep N` sleeps a random number of seconds up to `N` before doing anything, so a
fleet of hosts configured with the same crontab still spreads its reports out over two
hours instead of hitting the collector at once. (It is more portable than doing the
randomisation in the crontab with `$RANDOM`, which is a bash-ism.)

### Common options

| Option | Purpose |
|---|---|
| `--url URL` | POST the report to the collecting server |
| `--output, -o PATH` | also write the report to a file (`-` for stdout) |
| `--input, -i PATH` | send an existing report instead of collecting one (`-` for stdin) |
| `--config, --conf PATH` | read a configuration file first; command line wins |
| `--host STRING`, `--site NAME`, `--tag STRING` | override the report header fields |
| `--encrypt PATH\|PEM` | S/MIME-encrypt the report (a certificate file, or the PEM itself) |
| `--mode STRING` | `store-only`, `report-only` or `store-and-report` |
| `--disable-tls-checks` | skip server certificate verification |
| `--svmonreport, -s` | send the `svmon` report instead of the package list (AIX/EUDAT) |
| `--rndsleep, -r N` | sleep a random number of seconds, up to `N` |
| `--rpm/--dpkg-query/--pkg/--svmon/... PATH` | force the path of an external command |

`--manual` prints the full manual; `--help` prints the short usage. The same text is
installed as `pakiti-client(1)`.

### Configuration file

Comments start with `#`, values can use a heredoc, and command-line options override the
file:

```ini
#
# this is my pakiti-client configuration
#
url = https://pakiti.example.org/receiver
site = MYSITE
encrypt = <<EOT
-----BEGIN CERTIFICATE-----
...
-----END CERTIFICATE-----
EOT
```

### Exit status

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | runtime failure (collection, encryption, or the server refused the report) |
| 2 | usage error (unknown option, missing value, stray argument) |

On success **stderr is empty**; notifications (`report successfully sent`) and the
server's response body go to stdout. On failure the server's explanation and HTTP status
line are printed, so the cause reaches cron mail or journald.

## Report format

A report is three `#` separator lines, a header and the package list:

```
#
arch: x86_64
host: host.example.org
kernel: 5.14.0-70.el9.x86_64
packager: rpm
site: MYSITE
system: Red Hat Enterprise Linux 9.2
tag: fleet-a
version: 1
#
bash	0:5.1.8-6.el9	x86_64
glibc	0:2.34-60.el9	x86_64
#
```

Header lines are `name: value` and are sorted by name. Package lines are
`name<TAB>epoch:version-release<TAB>arch`. The `version` header is the report format
version, not the client version.

The report is POSTed with the query string `?protocol=5` (plus `&mode=...` when `--mode`
is given); `--no-protocol-version` drops `protocol`.

## Differences from the Perl client

Everything a server or a `--config` file can observe is unchanged. These are the
deliberate divergences, kept short and documented in full in
[`AGENTS_migration.md`](AGENTS_migration.md) §6:

- **One HTTP path.** The Perl client used LWP when available and fell back to shelling
  out to `curl`; there is now a single `net/http` path, so success means HTTP 2xx rather
  than "2xx, or a body ending in `OK`, depending on which transport was used".
- **The report is the request body**, not a shell argument. This removes an argument-injection
  hazard and the `ARG_MAX` limit that made multi-megabyte reports fail.
- **Commands are executed with an argv array**, never through `/bin/sh`.
- **Notifications go to stdout**, unconditionally. The Perl client wrote them to stderr,
  and only when stderr was a terminal.
- **Errors are diagnosable**: the failing command's stderr and the server's HTTP status
  and body are included.
- **`--site` replaces indented `site:` lines too** (the Perl version missed them).
- `--help` still prints the usage and exits **1**, as `pod2usage(1)` did.

One platform note: pure-Go `net` uses Go's own resolver, so NSS `hosts:` modules and
`systemd-resolved` mDNS names are not consulted. For a cron job POSTing to a known
collector, the default resolver configuration is what matters.

## Development

```sh
make test            # go test ./...  (includes the Perl-derived golden reports)
make e2e             # end-to-end against a local receiver
make e2e-roomy       # same, but a missing loopback listener is an error (what CI runs)
make dist            # static binaries for all four architectures
make man             # regenerate docs/pakiti-client.1 (needs only Go)
make check-version   # packaging version must match internal/version/version.go
make stage-rpm       # source tarball -> rpmbuild
make stage-deb       # source tarball -> dpkg-buildpackage
```

`testdata/golden/` holds the output of the frozen Perl client and is the compatibility
contract: `make golden` regenerates it (needs `perl`), and the Go tests must match it
byte for byte. Do not "fix" anything in `src/perl/` — it is the oracle.

## Licence

Licensed under the Apache License, Version 2.0. See [LICENCE](LICENCE).

The client originates from CERN and is maintained by CESNET. The Go implementation
reproduces the behaviour of the original Perl client, which is preserved in
[`src/perl/`](src/perl/).
