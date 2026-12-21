package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/jvanheerikhuize/lumen/internal/journal"
)

// report prints what the playback journal says, held against the claims in the specification (REQ-0019).
func report(args []string, dataDir string) int {
	flags := flag.NewFlagSet("lumen report", flag.ContinueOnError)
	days := flags.Int("days", 30, "how many days to look back")
	asJSON := flags.Bool("json", false, "print JSON")
	if args[0] != "report" {
		fmt.Fprintln(os.Stderr, "usage: lumen [report [--days N] [--json]]")
		return 2
	}
	if flags.Parse(args[1:]) != nil {
		return 2
	}
	events, err := journal.Open(dataDir).Read(*days)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lumen:", err)
		return 1
	}
	r := journal.Summarize(events, *days)
	if *asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(r)
	} else {
		fmt.Print(r.Text())
	}
	return 0
}
