package migrate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/engine"
	"github.com/versatile-sh/vxc/audit/internal/policy"
	"github.com/versatile-sh/vxc/audit/internal/yamlmini"
)

type plan struct {
	operators     map[string]bool
	tags          string
	jobs          int
	timeoutFactor float64
	minTimeout    string
	maxTimeout    string
	memoryLimit   string
	selectMode    string
	scope         string
	since         string
	cache         *string
	keep          bool
	format        string
	out           string
	env           []string
	baseline      string
	patterns      []string
	minScore      *float64
	maxSurvived   *int
	flagScore     *float64
	ignore        []policy.Waiver
}

func (p *plan) clone() *plan {
	c := *p
	c.operators = map[string]bool{}
	for k, v := range p.operators {
		c.operators[k] = v
	}
	c.env = slices.Clone(p.env)
	c.patterns = slices.Clone(p.patterns)
	c.ignore = slices.Clone(p.ignore)
	return &c
}

func (p *plan) addOperator(class string) {
	if p.operators == nil {
		p.operators = map[string]bool{}
	}
	p.operators[class] = true
}

func (p *plan) addIgnore(glob, reason string) {
	p.addWaiver(policy.Waiver{Path: glob, Reason: reason})
}

func (p *plan) addWaiver(w policy.Waiver) {
	if !slices.Contains(p.ignore, w) {
		p.ignore = append(p.ignore, w)
	}
}

func (p *plan) args() []string {
	out := []string{"-mutate"}
	add := func(flag, val string) { out = append(out, flag, quoteArg(val)) }
	if ops := p.operatorList(); ops != "" {
		add("-operators", ops)
	}
	if p.tags != "" {
		add("-tags", p.tags)
	}
	if p.jobs > 0 {
		add("-j", strconv.Itoa(p.jobs))
	}
	if p.timeoutFactor > 0 {
		add("-timeout-factor", fmtFloat(p.timeoutFactor))
	}
	if p.minTimeout != "" {
		add("-min-timeout", p.minTimeout)
	}
	if p.maxTimeout != "" {
		add("-max-timeout", p.maxTimeout)
	}
	if p.memoryLimit != "" {
		add("-test-memory-limit", p.memoryLimit)
	}
	if p.selectMode != "" {
		add("-select", p.selectMode)
	}
	if p.scope != "" {
		add("-scope", p.scope)
	}
	if p.since != "" {
		add("-since", p.since)
	}
	if p.cache != nil {
		out = append(out, "-cache="+cacheArg(*p.cache))
	}
	if p.keep {
		out = append(out, "-keep")
	}
	if p.format != "" {
		add("-format", p.format)
	}
	if p.out != "" {
		add("-o", p.out)
	}
	for _, e := range p.env {
		add("-env", e)
	}
	if p.flagScore != nil {
		add("-fail-under", fmtFloat(*p.flagScore))
	}
	if p.baseline != "" {
		add("-baseline", p.baseline)
	}
	for _, pat := range p.patterns {
		out = append(out, quoteArg(pat))
	}
	return out
}

func (p *plan) operatorList() string {
	var names []string
	for c, on := range p.operators {
		if on {
			names = append(names, c)
		}
	}
	slices.SortFunc(names, func(a, b string) int { return engine.Rank(a) - engine.Rank(b) })
	return strings.Join(names, ",")
}

func (p *plan) command(configPath string) string {
	args := p.args()
	if configPath != "" && !isDefaultConfig(configPath) {
		args = append(args[:1], append([]string{"-policy", quoteArg(configPath)}, args[1:]...)...)
	}
	return Tool + " " + strings.Join(args, " ")
}

type policyDoc map[string]any

func isDefaultConfig(path string) bool {
	return path == policy.FileName || path == policy.FileNameYAML || path == policy.FileNameYML
}

func (p *plan) policyJSON(existing []byte) ([]byte, error) {
	doc, err := p.policyDoc(existing, false)
	if err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", policy.FileName, err)
	}
	return append(out, '\n'), nil
}

func (p *plan) policyYAML(existing []byte) ([]byte, error) {
	doc, err := p.policyDoc(existing, true)
	if err != nil {
		return nil, err
	}
	return encodeYAML(doc), nil
}

func (p *plan) policyDoc(existing []byte, asYAML bool) (policyDoc, error) {
	doc := policyDoc{}
	if len(bytes.TrimSpace(existing)) > 0 {
		if err := doc.load(existing, asYAML); err != nil {
			return nil, fmt.Errorf("read existing config: %w", err)
		}
	}
	if err := doc.mergeScore(p.minScore); err != nil {
		return nil, err
	}
	if err := doc.mergeSurvived(p.maxSurvived); err != nil {
		return nil, err
	}
	if err := doc.mergeIgnore(p.ignore); err != nil {
		return nil, err
	}
	return doc, nil
}

func (d policyDoc) load(data []byte, asYAML bool) error {
	if !asYAML {
		return json.Unmarshal(data, &d)
	}
	root, err := yamlmini.Parse(data)
	if err != nil {
		return err
	}
	for _, k := range root.Keys {
		d[k] = nodeValue(root.M[k])
	}
	return nil
}

func (d policyDoc) mergeScore(v *float64) error {
	if v == nil {
		return nil
	}
	if cur, ok := d["min_score"]; ok {
		f, isNum := cur.(float64)
		if !isNum {
			return fmt.Errorf("existing min_score is not a number")
		}
		*v = max(*v, f)
	}
	d["min_score"] = *v
	return nil
}

func (d policyDoc) mergeSurvived(v *int) error {
	if v == nil {
		return nil
	}
	if cur, ok := d["max_survived"]; ok {
		f, isNum := cur.(float64)
		if !isNum {
			return fmt.Errorf("existing max_survived is not a number")
		}
		*v = min(*v, int(f))
	}
	d["max_survived"] = *v
	return nil
}

func (d policyDoc) mergeIgnore(add []policy.Waiver) error {
	if len(add) == 0 {
		return nil
	}
	var have []policy.Waiver
	if cur, ok := d["ignore"]; ok {
		raw, err := json.Marshal(cur)
		if err != nil {
			return fmt.Errorf("existing ignore: %w", err)
		}
		if err := json.Unmarshal(raw, &have); err != nil {
			return fmt.Errorf("existing ignore: %w", err)
		}
	}
	for _, w := range add {
		if !slices.Contains(have, w) {
			have = append(have, w)
		}
	}
	d["ignore"] = have
	return nil
}

func cacheArg(dir string) string {
	if dir == "" {
		return ""
	}
	return quoteArg(dir)
}
