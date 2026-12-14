package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/versatile-sh/vxc/audit/report"
)

func emit(opts options, rep *report.Report, gate *report.Gate, stdout io.Writer) (err error) {
	if opts.out == "-" {
		return writeOutput(stdout, rep, opts, gate)
	}
	f, err := os.Create(opts.out)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return writeOutput(f, rep, opts, gate)
}

func writeOutput(w io.Writer, rep *report.Report, opts options, gate *report.Gate) error {
	if opts.quiet {
		return report.WriteQuiet(w, rep)
	}
	return writeReport(w, rep, opts.format, gate, report.RenderOptions{Detail: opts.detail})
}

func writeReport(w io.Writer, rep *report.Report, format string, gate *report.Gate, ro report.RenderOptions) error {
	switch format {
	case "pretty", "text":
		return report.WritePrettyWith(w, rep, colourEnabled(w), gate, ro)
	case "md":
		return report.WriteMarkdownWith(w, rep, gate, ro)
	case "ai":
		return report.WriteAIWith(w, rep, ro)
	case "sarif":
		return report.WriteSARIF(w, rep)
	case "agent":
		return report.WriteAgentWith(w, rep, ro)
	case "junit":
		return report.WriteJUnit(w, rep, ro)
	case "html":
		return report.WriteHTML(w, rep, ro)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		return fmt.Errorf("write json: %w", err)
	}
	return nil
}

func colourEnabled(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
