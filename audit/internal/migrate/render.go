package migrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// WriteJSON prints res as indented JSON with its gaps section.
func WriteJSON(w io.Writer, res Result) error {
	out, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return fmt.Errorf("migrate: encode result: %w", err)
	}
	_, err = w.Write(append(out, '\n'))
	return err
}

// WriteText prints res as the mapping table, the config, the commands, the CI diff and the gaps.
func WriteText(w io.Writer, res Result, dryRun bool) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s migrate: %s\n", res.Tool, strings.Join(res.Peers, ", "))
	for _, s := range res.Sources {
		fmt.Fprintf(&b, "  source %s\n", s)
	}
	b.WriteString("\nmapping\n")
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "PEER\tSETTING\tOURS\tSTATUS\tREASON")
	for _, m := range res.Mappings {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", m.Peer, m.Setting, m.Ours, m.Status, m.Reason)
	}
	if err := tw.Flush(); err != nil {
		return fmt.Errorf("migrate: render table: %w", err)
	}
	writeConfigText(&b, res, dryRun)
	for _, c := range res.Commands {
		fmt.Fprintf(&b, "\ncommand\n  %s\n", c)
	}
	if res.Diff != "" {
		fmt.Fprintf(&b, "\nci diff\n%s", res.Diff)
	} else if len(res.CI) > 0 {
		b.WriteString("\nci lines found; run again with -ci to rewrite them\n")
	}
	for _, n := range res.Notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	writeGapsText(&b, res.Gaps)
	_, err := w.Write(b.Bytes())
	return err
}

func writeConfigText(b *bytes.Buffer, res Result, dryRun bool) {
	if res.Config == "" {
		return
	}
	verb := "wrote"
	if dryRun || !res.Written {
		verb = "would write"
	}
	fmt.Fprintf(b, "\n%s %s\n%s", verb, res.ConfigPath, res.Config)
}

func writeGapsText(b *bytes.Buffer, gaps []Gap) {
	fmt.Fprintf(b, "\ngaps: %d\n", len(gaps))
	for _, g := range gaps {
		fmt.Fprintf(b, "  %s  %s: %s\n", g.Peer, g.Setting, g.Reason)
	}
}
