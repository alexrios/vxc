package typedapi

import (
	"bytes"
	"encoding/json"
	"errors"
)

// ForbidigoPattern is one forbid entry of linters.settings.forbidigo: a mapping with pattern (p in v1 configs), pkg and
// msg, or a bare pattern string as v1 configs write it.
type ForbidigoPattern struct {
	Pattern string `json:"pattern"`
	Pkg     string `json:"pkg,omitempty"`
	Msg     string `json:"msg,omitempty"`
}

// UnmarshalJSON reads a forbid entry as a mapping or a string, refusing unknown keys.
func (p *ForbidigoPattern) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*p = ForbidigoPattern{Pattern: s}
		return nil
	}
	var m struct {
		Pattern *string `json:"pattern"`
		P       string  `json:"p"`
		Pkg     string  `json:"pkg"`
		Msg     string  `json:"msg"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return err
	}
	if m.Pattern == nil && m.P == "" {
		return errors.New("forbid entry without a pattern")
	}
	pattern := m.P
	if m.Pattern != nil {
		pattern = *m.Pattern
	}
	*p = ForbidigoPattern{Pattern: pattern, Pkg: m.Pkg, Msg: m.Msg}
	return nil
}

// ForbidigoSettings are the linters.settings.forbidigo keys of golangci-lint that the hosted forbidigo reads; nil
// exclude-godoc-examples keeps the default, true.
type ForbidigoSettings struct {
	Forbid               []ForbidigoPattern `json:"forbid"`
	ExcludeGodocExamples *bool              `json:"exclude-godoc-examples"`
	AnalyzeTypes         bool               `json:"analyze-types"`
}
