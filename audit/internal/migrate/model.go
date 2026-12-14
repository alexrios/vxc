package migrate

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Status tells how faithfully a peer setting maps onto ours.
type Status string

// The three mapping outcomes.
const (
	Exact       Status = "exact"
	Approximate Status = "approximate"
	Unsupported Status = "unsupported"
)

// Mapping is one peer setting, what it became here and how faithfully.
type Mapping struct {
	Peer    string `json:"peer"`
	Setting string `json:"setting"`
	Ours    string `json:"ours"`
	Status  Status `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Source  string `json:"source"`
}

// Gap is a peer setting with no equivalent here, tracked until none is left.
type Gap struct {
	Peer    string `json:"peer"`
	Setting string `json:"setting"`
	Reason  string `json:"reason"`
	Source  string `json:"source"`
}

type setting struct {
	key    string
	values []string
	source string
}

func (s setting) first() string {
	if len(s.values) == 0 {
		return ""
	}
	return s.values[0]
}

func (s setting) truth() bool {
	if len(s.values) == 0 {
		return true
	}
	b, err := strconv.ParseBool(strings.TrimSpace(s.values[0]))
	return err != nil || b
}

func (s setting) number() (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s.first()), 64)
	return f, err == nil
}

func (s setting) label() string {
	if len(s.values) == 0 {
		return s.key
	}
	return s.key + "=" + strings.Join(s.values, ",")
}

type recorder struct {
	peer     string
	mappings []Mapping
}

func (r *recorder) add(label, ours string, status Status, reason, source string) {
	r.mappings = append(r.mappings, Mapping{Peer: r.peer, Setting: label, Ours: ours, Status: status, Reason: reason, Source: source})
}

func (r *recorder) exact(s setting, ours string) {
	r.add(s.label(), ours, Exact, "", s.source)
}

func (r *recorder) approx(s setting, ours, reason string) {
	r.add(s.label(), ours, Approximate, reason, s.source)
}

func (r *recorder) gap(s setting, reason string) {
	r.add(s.label(), "-", Unsupported, reason, s.source)
}

func gapsOf(ms []Mapping) []Gap {
	seen := map[string]bool{}
	out := []Gap{}
	for _, m := range ms {
		id := m.Peer + "\x00" + m.Setting
		if m.Status != Unsupported || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, Gap{Peer: m.Peer, Setting: m.Setting, Reason: m.Reason, Source: m.Source})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Peer != out[j].Peer {
			return out[i].Peer < out[j].Peer
		}
		return out[i].Setting < out[j].Setting
	})
	return out
}

func percentToScore(p float64) float64 {
	return p / 100
}

func fmtFloat(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func quoteArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\"'$&|;<>()*?[]{}\\`!#") {
		return s
	}
	return fmt.Sprintf("'%s'", strings.ReplaceAll(s, "'", `'\''`))
}
