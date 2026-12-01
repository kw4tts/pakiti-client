// Package manpage renders the plain-text manual (internal/cli/manual.txt) as a roff man
// page, replacing the pod2man step of the legacy Makefile.
//
// The input format is a deliberately small subset so the manual stays editable by anyone:
//
//	pakiti-client(1) -- one-line description
//	== SECTION ==
//	blank line separates paragraphs
//	  two-space indented lines are examples / lists
//	everything else is running text, escaped for roff
package manpage

import (
	"fmt"
	"strings"
)

// Render produces a category 1 man page. center and release are the .TH arguments that
// the old Makefile passed to pod2man (-c and -r).
func Render(source, title, center, release string) string {
	var b strings.Builder
	lines := strings.Split(source, "\n")

	description := ""
	if header, rest, ok := strings.Cut(lines[0], " -- "); ok {
		title = strings.TrimSuffix(header, "(1)")
		description = rest
		lines = lines[1:]
	}

	// .TH NAME SECTION CENTER RELEASE
	fmt.Fprintf(&b, ".TH %s 1 \"\" \"%s\" \"%s\"\n", escape(title), center, release)
	b.WriteString(".\\\" Automatically generated from internal/cli/manual.txt -- do not edit\n")

	var paragraph []string
	flush := func() {
		if len(paragraph) == 0 {
			return
		}
		text := strings.Join(paragraph, " ")
		b.WriteString(escapeLines(text))
		b.WriteString("\n.PP\n")
		paragraph = paragraph[:0]
	}

	inExample := false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "== ") && strings.HasSuffix(line, " =="):
			flush()
			if inExample {
				b.WriteString(".fi\n")
				inExample = false
			}
			name := strings.TrimSuffix(strings.TrimPrefix(line, "== "), " ==")
			fmt.Fprintf(&b, ".SH %s\n", escape(name))
		case line == "":
			flush()
			if inExample {
				b.WriteString(".fi\n")
				inExample = false
			}
		case strings.HasPrefix(line, "  "):
			flush()
			if !inExample {
				b.WriteString(".nf\n")
				inExample = true
			}
			b.WriteString(escapeLines(strings.TrimRight(line, " ")))
			b.WriteString("\n")
		default:
			paragraph = append(paragraph, strings.TrimSpace(line))
		}
	}
	flush()
	if inExample {
		b.WriteString(".fi\n")
	}

	page := b.String()
	if description != "" {
		// Keep the one-liner available as the man page's opening sentence.
		page = strings.Replace(page, ".SH NAME\n", ".SH NAME\n"+escape(description)+"\n.PP\n", 1)
	}
	return page
}

// escapeLines escapes a whole line for roff: a line which would be read as a macro
// request (leading dot) is prefixed with \&, as is a leading apostrophe.
func escapeLines(s string) string {
	if s == "" {
		return s
	}
	if s[0] == '.' || s[0] == '\'' {
		s = `\&` + s
	}
	return strings.ReplaceAll(s, "-", "\\-")
}

func escape(s string) string { return escapeLines(s) }
