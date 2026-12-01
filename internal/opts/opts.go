// Package opts models the command line and configuration file of pakiti-client.
//
// It replaces Getopt::Long, Pod::Usage and the hand-rolled parse() from the Perl
// implementation (src/perl/pakiti-client lines 428-508), preserving these behaviours:
//
//   - every option may be given as --name, and Getopt::Long also accepts unique
//     abbreviations (--dis for --disable-tls-checks);
//   - "=" options take their value from the next argument or from --name=value;
//   - the command names (rpm, dpkg-query, ...) are options too, with values;
//   - --config is parsed first, then the command line is re-parsed on top of it,
//     so the command line wins;
//   - unknown options and stray positional arguments exit with status 2;
//   - --help exits with status 1 after printing the usage (Perl quirk, kept);
//   - --manual exits with status 0 after printing the full manual.
package opts

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/CESNET/pakiti-client/internal/cli"
)

// Action tells the caller to stop and print something instead of running.
type Action int

const (
	ActionRun Action = iota
	ActionHelp
	ActionManual
)

// Options is the resolved configuration: command line layered over the config file,
// with unset command paths filled in by lookup.
type Options struct {
	Action Action

	Config            string
	Encrypt           string // certificate path or inline PEM
	DisableTLSChecks  bool
	Host              string
	Input             string // "" or a path, "-" for stdin
	Mode              string
	NoProtocolVersion bool
	Output            string // "" or a path, "-" for stdout
	RandomSleep       int
	Site              string
	SvmonReport       bool
	Tag               string
	URL               string

	// Command paths, one per entry of commands.
	Commands map[string]string
}

// commands lists the external programs that may be overridden on the command line
// or in the configuration file. Order is irrelevant, it is a set.
var commands = []string{
	"dpkg-query", "hostname", "lsb_release", "openssl", "pkg", "rpm", "svmon", "uname",
}

// UsageError reports a command line or configuration problem. The caller maps it to
// exit status 2 (usage) or 1 (configuration) as the Perl code did.
type UsageError struct {
	Msg  string
	Code int
}

func (e *UsageError) Error() string { return e.Msg }

// Is reports whether target is a UsageError with the same exit code.
func (e *UsageError) Is(target error) bool {
	var t *UsageError
	return errors.As(target, &t) && t.Code == e.Code
}

// ExitStatusFor maps an error returned by Parse to a process exit status.
func ExitStatusFor(err error) int {
	var ue *UsageError
	if errors.As(err, &ue) && ue.Code != 0 {
		return ue.Code
	}
	return 1
}

func usageErr(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Code: 2}
}

// Help and manual text come from the single source of truth in internal/cli.
var (
	HelpText   = cli.HelpText
	ManualText = cli.ManualText
)

// kind describes how an option consumes arguments.
type kind int

const (
	flag kind = iota
	withValue
)

var kinds = map[string]kind{
	"config":              withValue,
	"encrypt":             withValue,
	"disable-tls-checks":  flag,
	"help":                flag,
	"host":                withValue,
	"input":               withValue,
	"manual":              flag,
	"mode":                withValue,
	"no-protocol-version": flag,
	"output":              withValue,
	"rndsleep":            withValue,
	"site":                withValue,
	"svmonreport":         flag,
	"tag":                 withValue,
	"url":                 withValue,
}

func init() {
	for _, c := range commands {
		kinds[c] = withValue
	}
}

// aliases maps the single-character forms Getopt::Long accepted (spec "|h|?") to their long
// names. Only the aliases the Perl client actually declared exist.
var aliases = map[string]string{
	"h": "help",
	"?": "help",
	"m": "manual",
	"i": "input",
	"o": "output",
	"r": "rndsleep",
	"s": "svmonreport",
}

// resolveName performs Getopt::Long's matching: an exact long name or alias wins, then a
// unique prefix of a long name.
func resolveName(name string) (string, bool) {
	if _, ok := kinds[name]; ok {
		return name, true
	}
	if long, ok := aliases[name]; ok {
		return long, true
	}
	var matches []string
	for k := range kinds {
		if strings.HasPrefix(k, name) {
			matches = append(matches, k)
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return name, false
}

// raw is the result of one pass over arguments: everything explicitly given, in
// command-line precedence order, before the config file is applied underneath.
type raw struct {
	values map[string]string
	flags  map[string]bool
	order  []string
	help   bool
	manual bool
	config string
}

// parseArgs performs one Getopt::Long pass over args.
func parseArgs(args []string) (*raw, error) {
	r := &raw{values: map[string]string{}, flags: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			if i+1 < len(args) {
				return nil, usageErr("pakiti-client: unexpected argument: %s", args[i+1])
			}
			return r, nil
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			return nil, usageErr("pakiti-client: unexpected argument: %s", arg)
		}
		name := strings.TrimLeft(arg, "-")
		var inline string
		hasInline := false
		if idx := strings.IndexByte(name, '='); idx >= 0 {
			inline, hasInline = name[idx+1:], true
			name = name[:idx]
		}
		resolved, ok := resolveName(name)
		if !ok {
			return nil, usageErr("pakiti-client: unknown option: %s", arg)
		}
		if kinds[resolved] == flag {
			if hasInline {
				return nil, usageErr("pakiti-client: option %s takes no value", arg)
			}
			r.flags[resolved] = true
		} else {
			value := inline
			if !hasInline {
				if i+1 >= len(args) {
					return nil, usageErr("pakiti-client: option %s requires a value", arg)
				}
				i++
				value = args[i]
			}
			r.values[resolved] = value
		}
		r.order = append(r.order, resolved)
		switch resolved {
		case "help":
			r.help = true
		case "manual":
			r.manual = true
		case "config":
			r.config = r.values[resolved]
		}
	}
	return r, nil
}

// Parse resolves the final Options. It needs the environment only to fill in command
// paths; callers that want hermetic tests may pass an explicit resolver instead
// (see ParseWith).
func Parse(args []string) (*Options, error) {
	return ParseWith(args, nil)
}

// ConfigError reports a problem with the configuration file body.
func ConfigError(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Code: 1}
}

// ParseWith is Parse with an injectable command resolver (used by tests).
func ParseWith(args []string, lookup func(name string) string) (*Options, error) {
	cli, err := parseArgs(args)
	if err != nil {
		return nil, err
	}
	o := &Options{Commands: map[string]string{}}
	base := cli
	if cli.config != "" {
		// First pass succeeded, so the config path is known; the Perl code then
		// re-parses argv with the config file defaults underneath.
		fileVals, err := ParseConfig(cli.config)
		if err != nil {
			return nil, err
		}
		base = merge(fileVals, cli)
	}
	apply(o, base)
	if cli.help {
		o.Action = ActionHelp
	}
	if cli.manual {
		o.Action = ActionManual
	}
	if lookup == nil {
		lookup = LookPath
	}
	for _, name := range commands {
		if o.Commands[name] == "" {
			o.Commands[name] = lookup(name)
		}
	}
	return o, nil
}

// merge layers explicit command line values over config file values. Flags are ORed.
func merge(fileVals, cli *raw) *raw {
	out := &raw{values: map[string]string{}, flags: map[string]bool{}}
	for k, v := range fileVals.values {
		out.values[k] = v
	}
	for k, v := range cli.values {
		out.values[k] = v
	}
	for k, v := range fileVals.flags {
		out.flags[k] = v
	}
	for k, v := range cli.flags {
		out.flags[k] = v
	}
	out.help, out.manual, out.config = cli.help, cli.manual, cli.config
	return out
}

// apply copies the raw values into Options.
func apply(o *Options, r *raw) {
	o.Config = r.values["config"]
	o.Encrypt = r.values["encrypt"]
	o.Host = r.values["host"]
	o.Input = r.values["input"]
	o.Mode = r.values["mode"]
	o.Output = r.values["output"]
	o.Site = r.values["site"]
	o.Tag = r.values["tag"]
	o.URL = r.values["url"]
	o.DisableTLSChecks = r.flags["disable-tls-checks"]
	o.NoProtocolVersion = r.flags["no-protocol-version"]
	o.SvmonReport = r.flags["svmonreport"]
	if v, ok := r.values["rndsleep"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			o.RandomSleep = -1 // surfaced by validation, not silently ignored
		} else {
			o.RandomSleep = n
		}
	}
	for _, name := range commands {
		if v, ok := r.values[name]; ok {
			o.Commands[name] = v
		}
	}
}

// ConfigKeys returns the sorted set of option names accepted in a configuration file.
func ConfigKeys() []string {
	keys := make([]string, 0, len(kinds))
	for k := range kinds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
