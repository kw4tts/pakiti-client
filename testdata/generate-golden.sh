#!/bin/sh
# Generate golden reports from the frozen Perl client (src/perl/pakiti-client).
#
# The Perl client cannot collect a full report on macOS or any host without /etc/*-release,
# because find_system dies with "unknown operating system" before find_packages runs. To pin
# the package-list half of the contract anyway, the embedded Perl program loads the client
# file for its sub definitions and drives find_packages / format_report directly.
#
# Usage: testdata/generate-golden.sh
#
# Output goes to testdata/golden/. Commit it; the Go tests compare against it.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/.." && pwd)
out="$here/golden"

mkdir -p "$out"
chmod +x "$here"/bin/* 2>/dev/null || true

perl - "$root/src/perl/pakiti-client" "$here" "$out" <<'PERL'
no warnings 'once';
use strict;
use warnings;

my ($client, $fixtures, $out) = @ARGV;

# The client uses these as package globals; the loaded subs read them.
our (%Option, $Script, $TempDir);
$Script = "pakiti-client";

# The client runs init(); main(); at the very end of its code, before __END__. Keep only the
# sub definitions: cut at __END__ and then drop the trailing init()/main() calls.
open(my $fh, "<", $client) or die "$client: $!";
my $code = do { local $/; <$fh> };
close($fh);
$code =~ s/^__END__\n.*//ms or die "$client has no __END__\n";
$code =~ s/\ninit\(\);\nmain\(\);\s*\z/\n/ or die "$client does not end with init(); main();\n";
eval $code;
die "cannot load $client: $@" if $@;

sub run_case {
    my (%opt) = @_;
    # find_packages embeds $data->{arch} in the pkg lines; find_system would have set it
    # from `uname -m` before the call, so seed it the same way.
    my $seed = delete $opt{__data} || {};
    %Option = %opt;
    my %data = %{$seed};
    find_packages(\%data);
    return format_report(\%data);
}

sub write_out {
    my ($name, $text) = @_;
    open(my $fh, ">", "$out/$name") or die "$out/$name: $!";
    print($fh $text);
    close($fh);
    print("wrote $out/$name\n");
}

my %base = (
    uname    => "$fixtures/bin/uname",
    hostname => "$fixtures/bin/hostname",
);

write_out("packages-rpm.txt",
    run_case(%base, rpm => "$fixtures/bin/rpm", "dpkg-query" => "", pkg => "", svmon => ""));
write_out("packages-dpkg.txt",
    run_case(%base, rpm => "", "dpkg-query" => "$fixtures/bin/dpkg-query", pkg => "", svmon => ""));
write_out("packages-pkg.txt",
    run_case(%base, rpm => "", "dpkg-query" => "", pkg => "$fixtures/bin/pkg", svmon => "",
             __data => { arch => "amd64" }));
write_out("packages-svmon.txt",
    run_case(%base, rpm => "", "dpkg-query" => "", pkg => "", svmon => "$fixtures/bin/svmon",
             svmonreport => 1));
PERL
