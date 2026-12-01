# The Perl client. Paths are relative to this directory so the same rules work from the
# repository root:

VERSION ?= 3.0.5

DESTDIR ?=
PREFIX  ?= /usr

.PHONY: all man install clean check

all: man

man:
	pod2man --center='Pakiti client' --release=$(VERSION) pakiti-client pakiti-client.1

install:
	install -D -m0755 pakiti-client $(DESTDIR)$(PREFIX)/bin/pakiti-client
	install -D -m0644 pakiti-client.1 $(DESTDIR)$(PREFIX)/share/man/man1/pakiti-client.1

check:
	perl -c pakiti-client

clean:
	rm -f pakiti-client.1
