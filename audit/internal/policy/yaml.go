package policy

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
)

// RunKey is the top-level key of a YAML policy that holds the run settings read by the command, not by the gate.
const RunKey = "run"

var gateKeys = []string{"min_score", "max_survived", "max_new_survived", "fail_on", "ignore", "include", "include_sha256"}

var waiverKeys = []string{"rule", "path", "test", "key", "line", "column", "operator", "reason", "expires"}

func decodeYAML(data []byte, allowRun bool) (Policy, error) {
	root, err := yamlmini.Parse(data)
	if err != nil {
		return Policy{}, fmt.Errorf("decode: %w", err)
	}
	var p Policy
	if !root.IsMap {
		return Policy{}, fmt.Errorf("decode: line %d: want a mapping of policy keys", root.Line)
	}
	for _, k := range root.Keys {
		n := root.M[k]
		if err := p.setYAMLKey(k, n, allowRun); err != nil {
			return Policy{}, fmt.Errorf("decode: line %d: %w", n.Line, err)
		}
	}
	p.canonicalizeRules()
	return p, p.validate()
}

func (p *Policy) setYAMLKey(k string, n *yamlmini.Node, allowRun bool) error {
	var err error
	switch k {
	case "min_score":
		var v float64
		if v, err = yamlFloat(k, n); err == nil {
			p.MinScore = &v
		}
	case "max_survived":
		var v int
		if v, err = yamlInt(k, n); err == nil {
			p.MaxSurvived = &v
		}
	case "max_new_survived":
		var v int
		if v, err = yamlInt(k, n); err == nil {
			p.MaxNewSurvived = &v
		}
	case "fail_on":
		p.FailOn, err = YAMLStrings(k, n)
	case "ignore":
		p.Ignore, err = yamlWaivers(n)
	case "include":
		p.Include, err = yamlString(k, n)
	case "include_sha256":
		p.IncludeSHA256, err = yamlString(k, n)
	case RunKey:
		if !allowRun {
			return errors.New("run is not allowed in an included policy")
		}
	default:
		return fmt.Errorf("unknown key %q (want %s or %s)", k, strings.Join(gateKeys, ", "), RunKey)
	}
	return err
}

func yamlWaivers(n *yamlmini.Node) ([]Waiver, error) {
	if n.Null {
		return nil, nil
	}
	if !n.IsList {
		return nil, errors.New("ignore: want a list of waivers")
	}
	out := make([]Waiver, 0, len(n.List))
	for _, item := range n.List {
		if !item.IsMap {
			return nil, fmt.Errorf("line %d: ignore: want a mapping per waiver", item.Line)
		}
		var w Waiver
		for _, k := range item.Keys {
			v, err := yamlString(k, item.M[k])
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", item.M[k].Line, err)
			}
			if err := setWaiverField(&w, k, v); err != nil {
				return nil, fmt.Errorf("line %d: %w", item.M[k].Line, err)
			}
		}
		out = append(out, w)
	}
	return out, nil
}

func setWaiverField(w *Waiver, k, v string) error {
	switch k {
	case "rule":
		w.Rule = v
	case "path":
		w.Path = v
	case "test":
		w.Test = v
	case "key":
		w.Key = v
	case "line", "column":
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("%s: %q is not an integer", k, v)
		}
		if k == "line" {
			w.Line = n
		} else {
			w.Column = n
		}
	case "operator":
		w.Operator = v
	case "reason":
		w.Reason = v
	case "expires":
		w.Expires = v
	default:
		return fmt.Errorf("unknown waiver key %q (want %s)", k, strings.Join(waiverKeys, ", "))
	}
	return nil
}

func yamlString(k string, n *yamlmini.Node) (string, error) {
	if n.IsMap || n.IsList {
		return "", fmt.Errorf("%s: want a scalar", k)
	}
	return n.Scalar, nil
}

func yamlFloat(k string, n *yamlmini.Node) (float64, error) {
	s, err := yamlString(k, n)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a number", k, s)
	}
	return v, nil
}

func yamlInt(k string, n *yamlmini.Node) (int, error) {
	s, err := yamlString(k, n)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not an integer", k, s)
	}
	return v, nil
}

// YAMLStrings reads n as a list of scalars, or as one scalar, for the key k.
func YAMLStrings(k string, n *yamlmini.Node) ([]string, error) {
	if n.Null {
		return nil, nil
	}
	if !n.IsList {
		s, err := yamlString(k, n)
		return []string{s}, err
	}
	out := make([]string, 0, len(n.List))
	for _, item := range n.List {
		s, err := yamlString(k, item)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
