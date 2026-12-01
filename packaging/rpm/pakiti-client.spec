%global debug_package %{nil}

Summary:	Patching status monitoring tool
Name:		pakiti-client
Version:	3.0.5
Release:	1%{?dist}
URL:		https://github.com/CESNET/pakiti-client
License:	ASL 2.0
Group:		Applications/Internet
Source0:	%{url}/archive/v%{version}.tar.gz

# The binary is built with CGO_ENABLED=0, so there is no libc or OpenSSL dependency at
# runtime: the whole point of the Go rewrite for deployment on RHEL/CentOS fleets.
# openssl is only needed when --encrypt is used, so it stays a hard requirement for now
# (see AGENTS_migration.md, "Packaging").
Requires:	openssl

%description
Pakiti provides a monitoring mechanism to check the patching status of
Linux systems.

This package provides the client part that is able to send information
about installed software to a defined Pakiti server.

It is a statically linked binary: no interpreter, interpreter modules or
shared libraries are required.

%prep
%setup -q

%build
export CGO_ENABLED=0
export GOCACHE=%{_builddir}/gocache
export GOPATH=%{_builddir}/gopath
%{__go} build -trimpath -buildvcs=false \
	-ldflags '-s -w -X github.com/CESNET/pakiti-client/internal/version.Version=%{version}' \
	-o pakiti-client .

%install
install -D -m755 pakiti-client  %{buildroot}%{_bindir}/pakiti-client
install -D -m644 docs/pakiti-client.1 %{buildroot}%{_mandir}/man1/pakiti-client.1

%files
%defattr(-,root,root,-)
%license LICENCE
%{_bindir}/pakiti-client
%{_mandir}/man1/pakiti-client.1

#%changelog
# See debian/changelog in src/perl/ for history before the Go rewrite.
