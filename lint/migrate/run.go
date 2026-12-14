package migrate

import (
	"fmt"
	"go/version"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (p *plan) run(d *doc, m map[string]any, source string) int {
	run := d.obj(m, "run")
	code := looseInt(d, run, "run", "issues-exit-code", 1)
	p.concurrency = looseInt(d, run, "run", "concurrency", 0)
	p.timeout = checkTimeout(d, run)
	checkChoice(d, run, "modules-download-mode", "invalid modules download path %s, only (mod|readonly|vendor) allowed", "mod", "readonly", "vendor")
	p.mod = d.str(run, "modules-download-mode")
	checkChoice(d, run, "relative-path-mode", "get base path: unknown relative path mode: %s", "gomod", "gitroot", "cfg", "wd")
	checkSortOrder(d, d.obj(m, "output"))
	p.keyNotes(d, m, source)
	if d.str(m, "version") == "2" {
		linters := d.obj(m, "linters")
		checkChoice(d, linters, "default", "unknown group: %s", "standard", "all", "none", "fast")
		checkFormatters(d, linters, d.obj(m, "formatters"))
		checkLintersEnabled(d, linters, d.obj(m, "formatters"))
	}
	if code != 1 && !p.delegateGaps {
		p.add(source, "run.issues-exit-code", "", Unsupported, "vxc.yml has no exit status setting: vxlint exits 1 on findings")
	}
	if goVersion := d.str(run, "go"); goVersion != "" {
		checkGoVersion(d, goVersion)
	}
	return code
}

func looseInt(d *doc, m map[string]any, section, key string, def int) int {
	v, ok := m[key]
	switch n := v.(type) {
	case nil:
		return def
	case bool:
		if n {
			return 1
		}
		return 0
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		if n == "" {
			return 0
		}
		i, err := strconv.ParseInt(n, 0, 64)
		if err == nil {
			return int(i)
		}
		d.failf(key, "cannot parse '%s.%s' as int: %v", section, key, err)
		return def
	}
	if ok {
		d.failf(key, "'%s.%s' expected type 'int', got unconvertible type '%T', value: '%v'", section, key, v, v)
	}
	return def
}

func checkTimeout(d *doc, run map[string]any) time.Duration {
	switch v := run["timeout"].(type) {
	case bool:
		if v {
			return 1
		}
	case int:
		return time.Duration(v)
	case int64:
		return time.Duration(v)
	case float64:
		return time.Duration(v)
	case string:
		t, err := time.ParseDuration(v)
		if err != nil {
			msg, _, _ := strings.Cut(err.Error(), ` "`)
			d.failf("timeout", "error decoding 'run.timeout': %s", msg)
		}
		return t
	case nil:
	default:
		d.failf("timeout", "'run.timeout' expected type 'time.Duration', got unconvertible type '%T', value: '%v'", v, v)
	}
	return 0
}

func checkChoice(d *doc, m map[string]any, key, format string, allowed ...string) {
	if v := d.str(m, key); v != "" && !slices.Contains(allowed, v) {
		d.failf(key, format, v)
	}
}

var formatterNames = []string{"gci", "gofmt", "gofumpt", "goimports", "golines", "swaggo"}

func checkFormatters(d *doc, linters, formatters map[string]any) {
	for _, n := range d.strs(linters, "enable") {
		if slices.Contains(formatterNames, n) {
			d.failf("enable", "%s is a formatter", n)
		}
	}
	for _, n := range d.strs(formatters, "enable") {
		if !slices.Contains(formatterNames, n) {
			d.failf("enable", "%s is not a formatter", n)
		}
	}
}

func checkLintersEnabled(d *doc, linters, formatters map[string]any) {
	sel := selection{enable: d.strs(linters, "enable"), disable: d.strs(linters, "disable")}
	switch d.str(linters, "default") {
	case "none":
	case "all":
		sel.base = d.allLinters()
	case "fast":
		sel.base = d.fastLinters()
	default:
		sel.base = v2Default
	}
	if len(sel.names()) == 0 && len(d.strs(formatters, "enable")) == 0 {
		d.failf("linters", "no linters enabled")
	}
}

func checkSortOrder(d *doc, output map[string]any) {
	var seen []string
	for _, e := range d.list(output, "sort-order") {
		name := fmt.Sprint(e)
		switch {
		case !slices.Contains([]string{"linter", "file", "severity"}, name):
			d.failf("sort-order", "unsupported sort-order name %q", name)
		case slices.Contains(seen, name):
			d.failf("sort-order", "the sort-order name %q is repeated several times", name)
		}
		seen = append(seen, name)
	}
}

type semVer struct {
	segments   []int64
	prerelease string
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isASCIILower(b byte) bool {
	return b >= 'a' && b <= 'z'
}

func isVersionIdentChar(b byte) bool {
	return isASCIIDigit(b) || isASCIILower(b) || (b >= 'A' && b <= 'Z') || b == '-' || b == '~'
}

func normalizeGoVersion(s string) string {
	for i := 0; i < len(s); i++ {
		if !isASCIIDigit(s[i]) || i+1 >= len(s) || s[i+1] != '.' {
			continue
		}
		k := i + 2
		for k < len(s) && isASCIIDigit(s[k]) {
			k++
		}
		if k == i+2 || k >= len(s) {
			continue
		}
		if s[k] == '.' && k+1 < len(s) && isASCIIDigit(s[k+1]) {
			return s[i:k]
		}
		m := k
		for m < len(s) && isASCIILower(s[m]) {
			m++
		}
		if m > k && m < len(s) && isASCIIDigit(s[m]) {
			return s[i:k]
		}
	}
	return s
}

func validDotIdents(s string) bool {
	if s == "" {
		return false
	}
	for part := range strings.SplitSeq(s, ".") {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			if !isVersionIdentChar(part[i]) {
				return false
			}
		}
	}
	return true
}

func parseSemVer(s string) (semVer, bool) {
	if s == "" {
		return semVer{}, false
	}
	pos := 0
	if s[0] == 'v' {
		pos++
	}
	var segs []int64
	for {
		start := pos
		for pos < len(s) && isASCIIDigit(s[pos]) {
			pos++
		}
		if pos == start {
			return semVer{}, false
		}
		n, err := strconv.ParseInt(s[start:pos], 10, 64)
		if err != nil {
			return semVer{}, false
		}
		segs = append(segs, n)
		if pos < len(s) && s[pos] == '.' {
			pos++
			continue
		}
		break
	}
	var pre string
	if pos < len(s) && s[pos] != '+' {
		end := strings.IndexByte(s[pos:], '+')
		if end < 0 {
			end = len(s)
		} else {
			end += pos
		}
		rawPre := s[pos:end]
		if rawPre == "-" {
			pre = "-"
		} else if rawPre[0] == '-' {
			body := rawPre[1:]
			if !validDotIdents(body) {
				return semVer{}, false
			}
			pre = body
		} else {
			if isASCIIDigit(rawPre[0]) || !validDotIdents(rawPre) {
				return semVer{}, false
			}
			pre = rawPre
		}
		pos = end
	}
	if pos < len(s) && s[pos] == '+' {
		if !validDotIdents(s[pos+1:]) {
			return semVer{}, false
		}
	}
	return semVer{segments: segs, prerelease: pre}, true
}

func parseNumericIdent(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if !isASCIIDigit(s[i]) {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func compareSemVer(a, b semVer) int {
	n := max(len(a.segments), len(b.segments))
	for i := range n {
		var av, bv int64
		if i < len(a.segments) {
			av = a.segments[i]
		}
		if i < len(b.segments) {
			bv = b.segments[i]
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	if a.prerelease == b.prerelease {
		return 0
	}
	if a.prerelease == "" {
		return 1
	}
	if b.prerelease == "" {
		return -1
	}
	ap := strings.Split(a.prerelease, ".")
	bp := strings.Split(b.prerelease, ".")
	limit := min(len(ap), len(bp))
	for i := range limit {
		if ap[i] == bp[i] {
			continue
		}
		an, aNum := parseNumericIdent(ap[i])
		bn, bNum := parseNumericIdent(bp[i])
		switch {
		case aNum && bNum:
			if an < bn {
				return -1
			}
			if an > bn {
				return 1
			}
		case aNum:
			return -1
		case bNum:
			return 1
		default:
			if c := strings.Compare(ap[i], bp[i]); c != 0 {
				return c
			}
		}
	}
	if len(ap) < len(bp) {
		if _, isNum := parseNumericIdent(bp[len(ap)]); isNum {
			return -1
		}
		return 1
	}
	if len(ap) > len(bp) {
		if _, isNum := parseNumericIdent(ap[len(bp)]); isNum {
			return 1
		}
		return -1
	}
	return 0
}

func checkGoVersion(d *doc, raw string) bool {
	trimmed := normalizeGoVersion(raw)
	target, ok := parseSemVer(trimmed)
	if !ok {
		d.failf("go", "malformed version: %s", trimmed)
		return false
	}
	lang := version.Lang(runtime.Version())
	cur, ok := parseSemVer(strings.TrimPrefix(lang, "go"))
	if ok && compareSemVer(cur, target) < 0 {
		d.failf("go", "the Go language version (%s) used to build vxlint is lower than the targeted Go version (%s)", lang, raw)
		return false
	}
	return true
}

func goAtLeast(raw, floor string) bool {
	target, ok := parseSemVer(strings.TrimPrefix(raw, "go"))
	if !ok {
		return false
	}
	minVer, ok := parseSemVer(floor)
	if !ok {
		return false
	}
	return compareSemVer(target, minVer) >= 0
}
