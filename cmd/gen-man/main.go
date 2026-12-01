// Command gen-man writes the man page from internal/cli/manual.txt.
//
// It replaces "pod2man ... > pakiti-client.1" from the legacy Makefile:
//
//	go run ./cmd/gen-man -o docs/pakiti-client.1
package main

import (
	"flag"
	"os"

	"github.com/CESNET/pakiti-client/internal/cli"
	"github.com/CESNET/pakiti-client/internal/manpage"
)

func main() {
	out := flag.String("o", "docs/"+cli.ManPageName, "output path for the generated man page")
	flag.Parse()

	page := manpage.Render(cli.ManualText(), "pakiti-client",
		cli.ManPageCenter, cli.ManPageRelease)
	if err := os.WriteFile(*out, []byte(page), 0o644); err != nil {
		os.Stderr.WriteString("gen-man: " + err.Error() + "\n")
		os.Exit(1)
	}
}
