# pakiti-client

Report the list of installed packages (and some machine facts) to a central
[Pakiti](https://github.com/CESNET/pakiti3) collecting server.

> **This is a native Python rewrite.** The client used to be a single Perl script; it is now
> a single Python file, and the Perl implementation is kept in
> [`src/orig-perl/pakiti-client/`](src/orig-perl/pakiti-client/) only as the behavioural
> reference and a one-release rollback path. The rewrite keeps the command line, the report
> format and the HTTP protocol byte-compatible, so an existing `--config` file and an
> existing server keep working unchanged.

Why it was rewritten: the client now runs from a **bare Python 3 interpreter** using only
the standard library — no virtualenv, no `pip install`, no LWP, no `curl`, no OpenSSL shell-out.
The only optional exception is `--encrypt` (S/MIME), which needs the
[`cryptography`](https://cryptography.io/) package (i.e. `python3-cryptography` on Almalinux);
everything else works with nothing installed beyond Python itself.

## Install

The client is a single self-contained file. Copy it somewhere on `PATH` and make it
executable:

```sh
install -m 0755 src/pakiti-client /usr/bin/pakiti-client
```

A man page can be generated from the built-in manual:

```sh
pakiti-client --manual > pakiti-client.1   # or review it inline with --manual
```

### Runtime requirements

| Need | Package | When |
|---|---|---|
| Python 3 (`python3`) | `python3` | always |
| `cryptography` module | `python3-cryptography` | only for `--encrypt` (S/MIME) |
| a CA bundle | `ca-certificates` | HTTPS server certificate verification |
| a package manager (`rpm`, `dpkg-query`, `pkg`, `svmon`) | already present | always, to list packages |

`/usr/bin/openssl` is **not** required. If a legacy config or script still passes
`--openssl PATH`, the client prints a notice to stdout and ignores the value; encryption
is done in-process with the `cryptography` module.

`--rpm`, `--dpkg-query`, `--pkg`, `--svmon`, `--hostname`, `--uname` and `--lsb-release`
let you pin the path of an external command (as in the Perl client).

Nothing else — in particular no Perl and no virtualenv.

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
| `--openssl PATH` | ignored (see below; kept for compatibility with the Perl client) |

`--manual` prints the full manual; `--help` prints the short usage. Run
`pakiti-client --manual` for the complete option list.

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

`encrypt` accepts either the path of a file containing the certificate or the certificate
itself as multi-line ASCII-armoured text (as above). Multiple `-----BEGIN CERTIFICATE-----`
blocks make the report readable by any of the listed recipients.

### Encryption

With `--encrypt`, the report is encrypted before being written or sent, using the CMS /
S-MIME format produced by:

```sh
openssl smime -encrypt -binary -aes-256-cbc -outform DER
```

The Python version produces the same envelope natively through the `cryptography` module;
`openssl` is never invoked. The server decrypts with the matching private key. If
`cryptography` is not installed, `--encrypt` fails with a clear error and the rest of the
client is unaffected.

For compatibility with the Perl client, `--openssl PATH` (or `openssl = …` in a config
file) is still accepted, but the value is ignored. When it is set, the client writes this
to stdout and continues:

```
pakiti-client: ignoring --openssl, using the builtin encryption library
```

### Exit status

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | runtime failure (collection, encryption, or the server refused the report) |
| 2 | usage error (unknown option, missing value, stray argument) |

On success **stderr is empty**; notifications (`report successfully sent`) and the
server's response body go to stdout. On failure the server's explanation and HTTP status
are printed, so the cause reaches cron mail or journald.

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
deliberate divergences:

- **One HTTP path.** The Perl client used LWP when available and fell back to shelling
  out to `curl`; there is now a single `urllib`/`ssl` path, so success means HTTP 2xx
  rather than "2xx, or a body ending in `OK`, depending on which transport was used".
- **The report is the request body**, not a shell argument. This removes an
  argument-injection hazard and the `ARG_MAX` limit that made multi-megabyte reports fail.
- **Commands are executed with an argv array**, never through `/bin/sh`.
- **Encryption is native** (`cryptography`), not a subprocess of `openssl`. A legacy
  `--openssl PATH` is accepted but ignored, and a notice saying so is printed to stdout.
- **Host/OS facts are collected natively** (`/proc`, `/etc/os-release`, `platform`) and
  only fall back to external commands when needed.
- **Errors are diagnosable**: the failing command's stderr and the server's HTTP status
  and body are included.
- `--help` still prints the usage and exits **1**, as `pod2usage(1)` did.

## Development

The Python client lives in [`src/pakiti-client`](src/pakiti-client) — one file, standard
library only. The original Perl client and its packaging are preserved, unmodified, in
[`src/orig-perl/pakiti-client/`](src/orig-perl/pakiti-client/).

The test suite uses only the standard library's `unittest`; there is nothing to install:

```sh
# from the repository root
rm -rf src/__pycache__ tests/__pycache__
python3 -m unittest discover -s tests -v
```

The tests never depend on the machine they run on: package managers are replaced by small
fake commands, OS detection reads fake release files, and reports are sent to a local HTTP
server (so the `TestSend` cases need permission to bind a loopback socket). The encryption
tests generate a throwaway certificate with the `openssl` CLI and are skipped automatically
if either `openssl` or `cryptography` is unavailable.

`src/orig-perl/` is the behavioural oracle — do not "fix" anything there.

## Licence

Licensed under the Apache License, Version 2.0. See [LICENCE](LICENCE).

The client originates from CERN and is maintained by CESNET. The Python implementation
reproduces the behaviour of the original Perl client, which is preserved in
[`src/orig-perl/pakiti-client/`](src/orig-perl/pakiti-client/).
