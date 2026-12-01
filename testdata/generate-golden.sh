#!/bin/sh
# Generate golden reports from the legacy Perl client.
#
# Run this on a Linux host (a container is fine) that has perl, then commit the output:
#
#   testdata/generate-golden.sh
#   git add testdata/golden && git commit -m "testdata: capture Perl reference reports"
#
# The Go implementation is then validated with `go test ./...`, which compares its output
# against these files. The script is deliberately dumb: the package-manager fixtures come
# from fake binaries in testdata/bin, so the reports are reproducible anywhere.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
client="$root/src/perl/pakiti-client"
out="$here/golden"

mkdir -p "$out"

# The Perl client is happy to use override command paths; make sure the fixtures are
# executable first.
chmod +x "$here"/bin/* 2>/dev/null || true

for os_fixture in "$here"/release/*; do
	[ -e "$os_fixture" ] || continue
	name=$(basename "$os_fixture" .txt)
	perl "$client" \
		--rpm "$here/bin/rpm" \
		--dpkg-query "" \
		--pkg "" \
		--uname "$here/bin/uname" \
		--hostname "$here/bin/hostname" \
		--host testhost \
		--site testsite \
		--tag testtag \
		--output "$out/report-$name.txt"
	echo "wrote $out/report-$name.txt"
done

# The /etc/*-release probes are compiled into the script, so on a real machine the above
# covers whichever probe fires; the release/ fixtures exist so the Go tests can feed
# osdetect directly with the same contents.
