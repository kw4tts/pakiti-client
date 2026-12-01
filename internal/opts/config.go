package opts

import (
	"fmt"
	"os"
	"strings"
)

// ParseConfig reads a configuration file and returns it as a raw option set.
//
// This is the port of parse() (src/perl/pakiti-client:428-460). The format is:
//
//	# comment
//	name = value
//	name = <<TAG
//	arbitrary
//	lines
//	TAG
//
// Key differences from Perl that are deliberate and harmless:
//
//   - a line that does not match "name = value" is a warning in Perl, not an error;
//     we do the same and continue;
//   - unknown names warn and are ignored;
//   - an unterminated heredoc is fatal.
func ParseConfig(path string) (*raw, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, ConfigError("pakiti-client: cannot open %s: %v", path, err)
	}
	r := &raw{values: map[string]string{}, flags: map[string]bool{}}
	var heredocName, heredocTag string
	var heredocBody strings.Builder

	flushHeredoc := func() {
		r.values[heredocName] = heredocBody.String()
		heredocName, heredocTag = "", ""
		heredocBody.Reset()
	}

	for _, line := range strings.Split(string(data), "\n") {
		if heredocTag != "" {
			if strings.TrimSpace(line) == heredocTag {
				flushHeredoc()
			} else {
				heredocBody.WriteString(line)
				heredocBody.WriteString("\n")
			}
			continue
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		name, value, ok := strings.Cut(trimmed, "=")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok {
			warnf("unexpected configuration line: %s", line)
			continue
		}
		if _, known := kinds[name]; !known {
			warnf("unexpected configuration option: %s", name)
			continue
		}
		if strings.HasPrefix(value, "<<") {
			heredocName, heredocTag = name, strings.TrimSpace(strings.TrimPrefix(value, "<<"))
			heredocBody.Reset()
			continue
		}
		if kinds[name] == flag {
			r.flags[name] = value != "0" && value != "false" && value != ""
			continue
		}
		r.values[name] = value
		r.order = append(r.order, name)
	}
	if heredocTag != "" {
		return nil, ConfigError("pakiti-client: missing heredoc tag: %s", heredocTag)
	}
	return r, nil
}

// warnf writes a non-fatal configuration warning to stderr, matching Perl's warn().
func warnf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "pakiti-client: "+format+"\n", args...)
}
