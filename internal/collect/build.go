package collect

import (
	"fmt"

	"github.com/CESNET/pakiti-client/internal/cpu"
	"github.com/CESNET/pakiti-client/internal/osdetect"
	"github.com/CESNET/pakiti-client/internal/pkg"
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

	kernel, arch, system, cpuModel, err := SystemFacts(sys, o)
	if err != nil {
		return nil, err
	}
	r.Set(report.FieldKernel, kernel)
	r.Set(report.FieldArch, arch)
	r.Set(report.FieldSystem, system)
	r.Set(report.FieldCPU, cpuModel)

	packagerName, packages, err := packages(sys, o, arch)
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
// Port of find_system (src/perl/pakiti-client:170-231). The order is observable: the
// kernel and arch are mandatory (output1), the CPU is best-effort, and an unrecognised
// operating system is fatal, as find_system's die() was.
func SystemFacts(sys System, o Options) (kernel, arch, system, cpuModel string, err error) {
	uname := o.Commands["uname"]
	if uname != "" {
		if kernel, err = run1(sys, uname, "-r"); err != nil {
			return "", "", "", "", err
		}
		if arch, err = run1(sys, uname, "-m"); err != nil {
			return "", "", "", "", err
		}
	}

	// The legacy code always set cpu when /proc/cpuinfo existed, even when the pipeline
	// produced only whitespace; an empty value is then omitted by format_report, which
	// skips undefined values. Reading the file twice also matches the original -f test
	// followed by the grep.
	if data, readErr := sys.ReadFile("/proc/cpuinfo"); readErr == nil {
		cpuModel = Strip(cpu.Model(data))
	}

	system, err = detectOS(sys, o)
	if err != nil {
		return "", "", "", "", err
	}
	if system == "" {
		return "", "", "", "", fmt.Errorf("pakiti-client: unknown operating system")
	}
	return kernel, arch, system, cpuModel, nil
}

// detectOS adapts the host to osdetect.Probes. Missing commands become nil runners, which
// makes the corresponding probe unavailable rather than an error, exactly like an empty
// $Option{lsb_release}.
func detectOS(sys System, o Options) (string, error) {
	probes := osdetect.Probes{
		Files: func(path string) ([]byte, bool) {
			data, err := sys.ReadFile(path)
			if err != nil {
				return nil, false
			}
			return data, true
		},
	}
	if uname := o.Commands["uname"]; uname != "" {
		probes.Uname = func(flag string) (string, error) {
			out, err := sys.Run(uname, flag)
			return string(out), err
		}
	}
	if lsb := o.Commands["lsb_release"]; lsb != "" {
		probes.LSBRelease = func(flag string) (string, error) {
			out, err := sys.Run(lsb, flag)
			return string(out), err
		}
	}
	return probes.Detect()
}

// Packages resolves the packager and its package lines, resolving the architecture itself
// with `uname -m`. Callers that already have it (Build) use packages instead.
//
// Port of find_packages (src/perl/pakiti-client:237-320). Selection (including the
// fall-through from a broken rpm database to dpkg-query) lives in pkg.Select; this
// function only adapts the host to pkg.Runner and repeats the legacy special case for
// --svmonreport without an svmon command.
func Packages(sys System, o Options) (string, string, error) {
	arch := ""
	if uname := o.Commands["uname"]; uname != "" {
		if out, err := sys.Run(uname, "-m"); err == nil {
			arch = Strip(string(out))
		}
	}
	return packages(sys, o, arch)
}

func packages(sys System, o Options, arch string) (string, string, error) {
	if o.SvmonReport && o.Commands["svmon"] == "" {
		return "", "", fmt.Errorf("pakiti-client: the svmon command is not available")
	}
	// The pkg back-end stamps every line with the architecture that find_system recorded.
	packager, body, err := pkg.Select(sys, o.Commands, o.SvmonReport, arch)
	if err != nil {
		return "", "", err
	}
	return packager.Name(), body, nil
}

// run1 is output1(): run, strip, fail when the output is empty.
func run1(sys System, path string, args ...string) (string, error) {
	out, err := sys.Run(path, args...)
	if err != nil {
		return "", err
	}
	s := Strip(string(out))
	if s == "" {
		return "", fmt.Errorf("pakiti-client: %s returned nothing", path)
	}
	return s, nil
}
