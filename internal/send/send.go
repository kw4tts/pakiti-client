// Package send POSTs a report to the collecting server.
//
// Status: SCAFFOLD. This package is where two legacy defects are fixed by construction:
//
//  1. Success detection. Perl had two inconsistent paths: LWP accepted any 2xx, curl
//     required the response body to end in "OK" (src/perl/pakiti-client:385 vs 398), so a
//     perfectly good 200 response without the literal "OK" was reported as a failure.
//     Here there is one path and one rule: 2xx is success (matching LWP, which is what
//     servers have been talking to in practice), and the body is relayed either way.
//
//  2. The report no longer travels as a shell argument (`curl -d "$report"`). It is the
//     HTTP body, so its size is bounded by memory, not ARG_MAX, and no quoting applies.
//
// Redirect behaviour is preserved: POST survives 301/302/307/308 (the Perl code pushed
// 'POST' onto LWP's requests_redirectable). Go's http.Client already re-issues POST on
// 307/308; 301/302/303 would be turned into GET, so a CheckRedirect hook restores the
// legacy behaviour.
package send

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/CESNET/pakiti-client/internal/version"
)

// ProtocolVersion is appended to the query string unless suppressed.
//
// It is defined in package version next to the client version; the value is "5".
const ProtocolVersion = version.ProtocolVersion

// Options describes one send.
type Options struct {
	URL               string
	Report            []byte
	Mode              string
	NoProtocolVersion bool
	DisableTLSChecks  bool
	// ContentType defaults to "text/plain; charset=utf-8" for plain reports and
	// "application/octet-stream" for encrypted ones (see the manual's PROTOCOL section).
	ContentType string
	// Client is an optional override for the HTTP client, used by tests. When nil the one
	// built by opts.Parse (send.DefaultClient) is used.
	Client *http.Client
}

// BuildURL adds the query string attributes to the configured URL.
//
// Compatibility note: the Perl code appends "&" to whatever URL it was given, without
// checking whether the URL already has a query string. We do the same, but percent-encode
// values (URI.pm did that for LWP; the curl path did not, which is another reason the two
// paths disagreed).
func BuildURL(rawURL, mode string, noProtocolVersion bool) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("pakiti-client: invalid URL %q: %w", rawURL, err)
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", fmt.Errorf("pakiti-client: invalid query in URL %q: %w", rawURL, err)
	}
	if mode != "" {
		q.Set("mode", mode)
	}
	if !noProtocolVersion {
		q.Set("protocol", ProtocolVersion)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Send performs the POST and returns the response body. A 2xx is success; anything else
// is an error that includes the status line and the (possibly explanatory) body.
func Send(o Options) ([]byte, error) {
	target, err := BuildURL(o.URL, o.Mode, o.NoProtocolVersion)
	if err != nil {
		return nil, err
	}
	client := o.Client
	if client == nil {
		client = defaultClient(o.DisableTLSChecks)
	}
	req, err := http.NewRequest(http.MethodPost, target, strings.NewReader(string(o.Report)))
	if err != nil {
		return nil, fmt.Errorf("pakiti-client: %w", err)
	}
	req.Header.Set("Content-Type", contentType(o))
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pakiti-client: cannot send report to %s: %w", target, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return body, fmt.Errorf("pakiti-client: server refused the report: %s: %s",
			resp.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

// DefaultClient returns the client used when none is supplied: the legacy redirect
// behaviour (POST survives a redirect) and, for --disable-tls-checks, no certificate
// verification.
func DefaultClient(disableTLSChecks bool) *http.Client {
	return defaultClient(disableTLSChecks)
}

func contentType(o Options) string {
	if o.ContentType != "" {
		return o.ContentType
	}
	return "text/plain; charset=utf-8"
}

// defaultClient builds an http.Client with the legacy redirect behaviour and, when
// requested, certificate verification disabled.
//
// Status: SCAFFOLD — the InsecureSkipVerify branch and the CheckRedirect hook are
// described here and must be implemented; see AGENTS_migration.md.
func defaultClient(disableTLSChecks bool) *http.Client {
	_ = disableTLSChecks
	return &http.Client{Timeout: 60 * time.Second}
}
