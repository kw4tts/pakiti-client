// Package cpu extracts the CPU model name from /proc/cpuinfo.
//
// The legacy implementation shells out:
//
//	grep "model name" /proc/cpuinfo | sort -u | awk -F ":" '{print$2}'
//
// which has three problems: it requires GNU awk syntax to survive the shell, it depends
// on grep/sort/awk being installed, and it emits every distinct model name separated by
// newlines (which then collapse to spaces only because execx.Strip is applied). Reading
// the file directly removes the subprocesses and the portability problem (BSD grep/awk).
package cpu

import "strings"

// Model returns the CPU model name recorded by the kernel, or "" if unavailable. The
// value is not stripped; callers run it through execx.Strip like the Perl code did.
func Model(procCPUInfo []byte) string {
	var models []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(procCPUInfo), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) != "model name" {
			continue
		}
		m := strings.TrimSpace(value)
		if m == "" || seen[m] {
			continue
		}
		seen[m] = true
		models = append(models, m)
	}
	// sort -u in the pipeline sorted the resulting lines; sorting again keeps the
	// output stable and identical for hosts with heterogeneous cores.
	sortStrings(models)
	return strings.Join(models, "\n")
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
