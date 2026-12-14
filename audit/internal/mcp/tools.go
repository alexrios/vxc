package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/versatile-sh/vxc/audit/report"
)

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	run         func(args json.RawMessage) toolResult
}

type content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content []content `json:"content"`
	IsError bool      `json:"isError,omitempty"`
}

func text(s string) toolResult {
	return toolResult{Content: []content{{Type: "text", Text: s}}}
}

func failed(format string, a ...any) toolResult {
	r := text(fmt.Sprintf(format, a...))
	r.IsError = true
	return r
}

func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "devel"
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func prop(typ, desc string) map[string]any {
	return map[string]any{"type": typ, "description": desc}
}

func tools() []tool {
	return []tool{
		{Name: "analyze", Description: "Run vxaudit on Go packages and return the compact AI report: bad tests, pseudo-tested functions, redundant tests.",
			InputSchema: schema(map[string]any{
				"patterns": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Go package patterns, default ./..."},
				"dir":      prop("string", "Directory to analyze from"),
				"mutate":   prop("boolean", "Run the mutation pass"),
				"prune":    prop("boolean", "Prove the smallest suite (needs mutate)"),
				"since":    prop("string", "Mutate only functions changed since this git revision"),
				"oracle":   prop("integer", "Re-check this many verdicts independently"),
			}), run: analyze},
		{Name: "report", Description: "Render a saved vxaudit JSON report.",
			InputSchema: schema(map[string]any{
				"path":   prop("string", "Path of the JSON report"),
				"format": map[string]any{"type": "string", "enum": []string{"ai", "md", "agent", "json"}, "description": "Output format, default ai"},
			}, "path"), run: renderReport},
		{Name: "explain", Description: "Explain a vxaudit rule and how to fix it.",
			InputSchema: schema(map[string]any{"rule": prop("string", "Rule id such as VXA001")}, "rule"), run: explain},
		{Name: "next_task", Description: "Return the single highest-gain task of a saved report, so one thing is fixed at a time.",
			InputSchema: schema(map[string]any{
				"path": prop("string", "Path of the JSON report"),
				"skip": prop("integer", "Tasks to skip, default 0"),
			}, "path"), run: nextTask},
		{Name: "kill", Description: "Brief for killing one surviving mutant: function source, mutant diff, nearest test, a ready prompt and the verify-test command.",
			InputSchema: schema(map[string]any{
				"report": prop("string", "Path of the JSON report"),
				"mutant": prop("integer", "Id of a surviving mutant; default the first survivor"),
			}, "report"), run: kill},
	}
}

func callTool(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: codeParams, Message: "invalid params"}
	}
	for _, t := range tools() {
		if t.Name == p.Name {
			return t.run(p.Arguments), nil
		}
	}
	return nil, &rpcError{Code: codeParams, Message: "unknown tool: " + p.Name}
}

func renderReport(raw json.RawMessage) toolResult {
	var a struct {
		Path   string `json:"path"`
		Format string `json:"format"`
	}
	if err := decodeArgs(raw, &a); err != nil || a.Path == "" {
		return failed("path is required")
	}
	r, err := report.Load(a.Path)
	if err != nil {
		return failed("%v", err)
	}
	var buf bytes.Buffer
	switch a.Format {
	case "", "ai":
		err = report.WriteAI(&buf, r)
	case "md":
		err = report.WriteMarkdown(&buf, r)
	case "agent":
		err = report.WriteAgent(&buf, r)
	case "json":
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		err = enc.Encode(r)
	default:
		return failed("unknown format %q: use ai, md, agent or json", a.Format)
	}
	if err != nil {
		return failed("render report: %v", err)
	}
	return text(buf.String())
}

func nextTask(raw json.RawMessage) toolResult {
	var a struct {
		Path string `json:"path"`
		Skip int    `json:"skip"`
	}
	if err := decodeArgs(raw, &a); err != nil || a.Path == "" || a.Skip < 0 {
		return failed("path is required and skip must not be negative")
	}
	r, err := report.Load(a.Path)
	if err != nil {
		return failed("%v", err)
	}
	var buf bytes.Buffer
	if err := report.WriteAgent(&buf, r); err != nil {
		return failed("render tasks: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if lines[0] == "" || a.Skip >= len(lines) {
		return text("no task left")
	}
	return text(lines[a.Skip])
}

func decodeArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, v)
}
