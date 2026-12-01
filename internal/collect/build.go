package collect

import (
	"fmt"

	"github.com/CESNET/pakiti-client/internal/report"
)

// Build is the "prepare a new report" path of main(): fill in the version/site/tag fields,
// then host, system, cpu and packages.
//
// The order matters only for error messages: host is resolved first, so a machine with an
// undetectable host name fails before spending time on the package database.
func Build(sys System, o Options) (*report.Report, error) {
	r := report.New()
	r.Set(report.FieldSite, o.Site)
	r.Set(report.FieldTag, o.Tag)

	host, err := Host(sys, o)
	if err != nil {
		return nil, err
	}
	r.Set(report.FieldHost, host)

	kernel, arch, system, cpu, err := SystemFacts(sys, o)
	if err != nil {
		return nil, err
	}
	r.Set(report.FieldKernel, kernel)
	r.Set(report.FieldArch, arch)
	r.Set(report.FieldSystem, system)
	r.Set(report.FieldCPU, cpu)

	packagerName, packages, err := Packages(sys, o)
	if err != nil {
		return nil, err
	}
	r.Set(report.FieldPackager, packagerName)
	r.Packages = packages
	return r, nil
}

// Host resolves the host name: --host, then `hostname --fqdn`, then `hostname --long`, then
// `uname -n`. Port of find_host (src/perl/pakiti-client:140-164).
func Host(sys System, o Options) (string, error) {
	if o.Host != "" {
		return Strip(o.Host), nil
	}
	if hn := o.Commands["hostname"]; hn != "" {
		for _, flag := range []string{"--fqdn", "--long"} {
			out, err := sys.Run(hn, flag)
			if err == nil {
				if s := Strip(string(out)); s != "" {
					return s, nil
				}
			}
		}
	}
	if un := o.Commands["uname"]; un != "" {
		if out, err := sys.Run(un, "-n"); err == nil {
			if s := Strip(string(out)); s != "" {
				return s, nil
			}
		}
	}
	return "", fmt.Errorf("pakiti-client: unknown host name")
}

// SystemFacts resolves kernel, architecture, OS and CPU model.
//
// Port target: find_system (src/perl/pakiti-client:170-231) plus the cpuinfo pipeline.
func SystemFacts(sys System, o Options) (kernel, arch, system, cpu string, err error) {
	return "", "", "", "", fmt.Errorf("pakiti-client: system detection not implemented yet")
}

// Packages resolves the packager and its package lines.
//
// Port target: find_packages (src/perl/pakiti-client:237-320).
func Packages(sys System, o Options) (string, []string, error) {
	return "", nil, fmt.Errorf("pakiti-client: package collection not implemented yet")
}
