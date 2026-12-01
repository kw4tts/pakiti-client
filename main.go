// Command pakiti-client reports the list of installed packages and machine facts to a
// central Pakiti server.
//
// This is a Go rewrite of the legacy Perl implementation kept in src/perl/. The observable
// behaviour (report format, options, query string, exit codes) is the compatibility
// contract; see AGENTS_migration.md.
package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/CESNET/pakiti-client/internal/collect"
	"github.com/CESNET/pakiti-client/internal/encrypt"
	"github.com/CESNET/pakiti-client/internal/opts"
	"github.com/CESNET/pakiti-client/internal/report"
	"github.com/CESNET/pakiti-client/internal/send"
)

func main() {
	o, err := opts.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(opts.ExitStatusFor(err))
	}

	switch o.Action {
	case opts.ActionHelp:
		fmt.Fprint(os.Stdout, opts.HelpText())
		// Perl's pod2usage(1) exits 1 for --help; kept for compatibility.
		os.Exit(1)
	case opts.ActionManual:
		fmt.Fprint(os.Stdout, opts.ManualText())
		return
	}

	if o.RandomSleep < 0 {
		fmt.Fprintf(os.Stderr, "pakiti-client: invalid value for --rndsleep\n")
		os.Exit(2)
	}
	if o.RandomSleep > 0 {
		time.Sleep(time.Duration(rand.IntN(o.RandomSleep)) * time.Second)
	}

	client := send.DefaultClient(o.DisableTLSChecks)
	if err := run(o, client, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}

// run is the pipeline: input -> report -> [encrypt] -> [output] -> [send].
//
// client is the HTTP client used when --url is given; nil means the default one.
func run(o *opts.Options, client *http.Client, stdout, stderr io.Writer) error {
	text, err := obtain(o)
	if err != nil {
		return err
	}

	body := []byte(text)
	contentType := "text/plain; charset=utf-8"
	if o.Encrypt != "" {
		body, err = encrypt.Encrypter{OpenSSL: o.Commands["openssl"], Certificate: o.Encrypt}.Encrypt(body)
		if err != nil {
			return err
		}
		contentType = "application/octet-stream"
	}

	// The Perl client defaulted --output to "-" only when there was no --url, and announced
	// "report successfully printed/written" on STDERR when it was a terminal. The
	// notification now goes to stdout, as in the send path (see below).
	output := o.Output
	if output == "" && o.URL == "" {
		output = "-"
	}
	switch output {
	case "":
	case "-":
		if _, err := stdout.Write(body); err != nil {
			return err
		}
		if _, err := io.WriteString(stdout, "report successfully printed\n"); err != nil {
			return err
		}
	default:
		if err := os.WriteFile(output, body, 0o644); err != nil {
			return fmt.Errorf("pakiti-client: cannot create %s: %w", output, err)
		}
		if _, err := io.WriteString(stdout, "report successfully written\n"); err != nil {
			return err
		}
	}

	// The Perl client printed the response body followed by "report successfully sent" to
	// STDERR (only when STDERR was a terminal). Both go to stdout here, unconditionally: the
	// notification is not an error, and a cron job's stderr should stay empty on success.
	if o.URL != "" {
		resp, err := send.Send(send.Options{
			URL:               o.URL,
			Report:            body,
			Mode:              o.Mode,
			NoProtocolVersion: o.NoProtocolVersion,
			DisableTLSChecks:  o.DisableTLSChecks,
			ContentType:       contentType,
			Client:            client,
		})
		if len(resp) > 0 {
			if _, werr := stdout.Write(resp); werr != nil {
				if err == nil {
					return werr
				}
			}
			// Keep the status line on its own line even when the server body does not
			// end with a newline (Perl had the same problem, across two streams).
			if resp[len(resp)-1] != '\n' {
				if _, werr := io.WriteString(stdout, "\n"); werr != nil && err == nil {
					return werr
				}
			}
		}
		if err != nil {
			return err
		}
		if _, werr := io.WriteString(stdout, "report successfully sent\n"); werr != nil {
			return werr
		}
	}
	return nil
}

// obtain returns the report text: either an existing one (--input, with --site applied) or a
// freshly collected one.
func obtain(o *opts.Options) (string, error) {
	if o.Input == "" {
		r, err := collect.Build(hostSystem{}, collect.Options{
			Host:        o.Host,
			Site:        o.Site,
			Tag:         o.Tag,
			SvmonReport: o.SvmonReport,
			Commands:    o.Commands,
		})
		if err != nil {
			return "", err
		}
		return r.Render(), nil
	}
	var data []byte
	var err error
	if o.Input == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(o.Input)
	}
	if err != nil {
		return "", fmt.Errorf("pakiti-client: cannot read report: %w", err)
	}
	text := strings.TrimSuffix(string(data), "\x00")
	if o.Site != "" {
		text = report.OverrideSite(text, o.Site)
	}
	return text, nil
}
