Fixtures for the golden-report comparison.

bin/       fake rpm / dpkg-query / pkg / svmon / uname / hostname programs. They print
           canned output and are passed to the client with --rpm, --dpkg-query, ... so the
           report does not depend on the host's package database.

release/   /etc/*-release content snippets (redhat-release, fedora-release, os-release,
           SuSE-release). The Perl client reads these paths directly, so the golden
           generator only covers whichever probe fires on the machine it runs on; the Go
           tests feed these files to internal/osdetect directly.

golden/    report-<name>.txt produced by src/perl/pakiti-client via
           generate-golden.sh. These are the compatibility contract: the Go client must
           produce byte-identical output. Nothing here yet -- run generate-golden.sh on a
           Linux host and commit the result.
