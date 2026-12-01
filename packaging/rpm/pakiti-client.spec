%global debug_package %{nil}

Summary:	Patching status monitoring tool
Name:		pakiti-client
Version:	3.0.5
Release:	1%{?dist}
URL:		https://github.com/CESNET/pakiti-client
License:	ASL 2.0
Group:		Applications/Internet
Source0:	%{url}/archive/v%{version}.tar.gz

BuildRequires:	golang

# The client is a static binary: the only runtime tools are openssl (for S/MIME when
# --encrypt is used) and a CA bundle for certificate verification (ca-certificates ships
# /etc/pki/tls/certs/ca-bundle.crt, which openssl alone does not).
Requires:	openssl
Requires:	ca-certificates

# Cutover (AGENTS_migration.md §7.8): the Perl package was shipped under this same Name and
# owns the same /usr/bin/pakiti-client. The Provides/Obsoletes/Conflicts on
# pakiti-client-perl let a plain `dnf upgrade` replace it instead of stopping with a file
# conflict. Drop all three once the Perl package is retired.
#
# On Debian the equivalent is Replaces/Breaks in packaging/deb/debian/control.
Provides:	pakiti-client-perl = %{version}-%{release}
Obsoletes:	pakiti-client-perl < %{version}-%{release}
Conflicts:	pakiti-client-perl < %{version}-%{release}

%description
Pakiti provides a monitoring mechanism to check the patching status of
Linux systems.

This package provides the client part that is able to send information
about installed software to a defined Pakiti server.

The client is a statically linked Go binary (CGO_ENABLED=0): it needs no Perl
interpreter, no Perl modules and no shared TLS library at runtime.

%prep
%setup -q

%build
# Fully self-contained: no cgo, so neither glibc nor OpenSSL is linked in. The version and
# protocol version are single-sourced from internal/version/version.go; the release watch
# in CI refuses a Version: line that disagrees with it (see `make check-version`).
export CGO_ENABLED=0
export GOCACHE=%{_builddir}/gocache
export GOPATH=%{_builddir}/gopath
export GOFLAGS=-buildvcs=false
export GOTOOLCHAIN=local
%{__go} build -trimpath -ldflags "-s -w" -o pakiti-client .

%check
%{__go} vet ./...
%{__go} test ./...

%install
install -D -m0755 pakiti-client %{buildroot}%{_bindir}/pakiti-client
install -D -m0644 docs/pakiti-client.1 %{buildroot}%{_mandir}/man1/pakiti-client.1

%files
%defattr(-,root,root,-)
%license LICENCE
%{_bindir}/pakiti-client
%{_mandir}/man1/pakiti-client.1

#%changelog
# See src/perl/debian/changelog for history before the Go rewrite.
