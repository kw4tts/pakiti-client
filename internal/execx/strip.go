package execx

import (
	"strings"
	"unicode"
)

// Strip is the port of strip() (src/perl/pakiti-client:54-63): trim, collapse runs of
// whitespace to a single space, and drop everything outside printable ASCII
// (0x20-0x7e). It is applied to every value that ends up in a report header, so it is
// part of the compatibility contract.
func Strip(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	pendingSpace := false
	for _, r := range s {
		switch {
		case r > 0x7e || (r < 0x20 && !unicode.IsSpace(r)):
			// Drop non-printable ASCII and all non-ASCII, like s/[^\x20-\x7e]+//g.
			continue
		case unicode.IsSpace(r) || r == 0x20:
			pendingSpace = b.Len() > 0
			continue
		}
		if pendingSpace {
			b.WriteByte(' ')
			pendingSpace = false
		}
		b.WriteRune(r)
	}
	return b.String()
}
