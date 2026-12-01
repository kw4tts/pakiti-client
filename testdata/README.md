Fixtures for the golden-report comparison.

bin/       Fake rpm / dpkg-query / pkg / svmon / uname / hostname / lsb_release programs.
           Each prints the canned output in the sibling .txt file, and every one of them is
           passed to the client with --rpm, --dpkg-query, ... so the report does not depend
           on the host's package database. They are POSIX sh, so they run on macOS too.

release/   /etc/*-release content snippets (redhat-release, fedora-release, os-release for
           Fedora/RHEL/Debian, SuSE-release). The Perl client reads these paths directly,
           so the golden generator cannot cover the OS probes; the Go tests feed these files
           to internal/osdetect directly.

golden/    Output of the frozen Perl client, produced by generate-golden.sh. These are the
           compatibility contract: the Go client must produce byte-identical output. The
           files are the *whole* report; note that the pkg and svmon blocks span two
           physical lines per entry (see AGENTS_migration.md §4.6–4.7).
