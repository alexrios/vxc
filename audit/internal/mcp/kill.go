package mcp

import (
	"encoding/json"

	"github.com/versatile-sh/vxc/audit/internal/gen"
	"github.com/versatile-sh/vxc/audit/report"
)

func kill(raw json.RawMessage) toolResult {
	var a struct {
		Report string `json:"report"`
		Mutant int    `json:"mutant"`
	}
	if err := decodeArgs(raw, &a); err != nil || a.Report == "" || a.Mutant < 0 {
		return failed("report is required and mutant must not be negative")
	}
	r, err := report.Load(a.Report)
	if err != nil {
		return failed("%v", err)
	}
	brief, err := gen.NewBrief(r, a.Report, a.Mutant)
	if err != nil {
		return failed("%v", err)
	}
	data, err := json.MarshalIndent(brief, "", "  ")
	if err != nil {
		return failed("encode brief: %v", err)
	}
	return text(string(data))
}
