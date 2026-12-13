package migrate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/golangcisettings"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

var v2Default = []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}

type selection struct {
	base, enable, disable []string
	all                   bool
}

func (s selection) on(n string) bool {
	return !slices.Contains(s.disable, n) && (s.all || slices.Contains(s.base, n) || slices.Contains(s.enable, n))
}

func (s selection) names() []string {
	var out []string
	for _, n := range append(slices.Clone(s.base), s.enable...) {
		if !slices.Contains(s.disable, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func levelOf(s string) string {
	if s == "" || s == "error" {
		return "error"
	}
	return "warn"
}

func golangciFlag(d *doc, m map[string]any, key string) bool {
	switch m[key].(type) {
	case map[string]any, []any:
		d.fail(key, "true or false")
		return true
	}
	return flagOr(d, m, key, true)
}

func (p *plan) golangci(d *doc, m map[string]any, source string) string {
	p.pathMode = d.str(d.obj(m, "run"), "relative-path-mode")
	v2 := false
	switch d.str(m, "version") {
	case "2":
		v2 = true
	case "", "1":
	default:
		d.fail("version", `"1" or "2"`)
	}
	kind := "golangci-lint v1"
	if v2 {
		kind = "golangci-lint v2"
	}
	p.v1 = !v2
	linters := d.obj(m, "linters")
	var sel selection
	named := d.strs(linters, "enable")
	sel.enable, sel.disable = named, d.strs(linters, "disable")
	var settings, written map[string]any
	var v1 config.V1Migration
	if v2 {
		switch d.str(linters, "default") {
		case "none":
		case "all":
			sel.base = d.allLinters()
		case "fast":
			sel.base = d.fastLinters()
		default:
			sel.base = v2Default
		}
		settings = d.obj(linters, "settings")
		written = settings
		unknownLinters(d, sel, d.obj(settings, "custom"))
		p.fastOnly(d, linters, m, &sel, source)
	} else {
		v1 = config.MigrateV1Linters(config.V1Linters{
			EnableAll: d.flagStrict(linters, "enable-all"), DisableAll: d.flagStrict(linters, "disable-all"), Fast: d.flagStrict(linters, "fast"),
			Enable: named, Disable: sel.disable, Presets: d.strs(linters, "presets"),
		})
		sel.enable, sel.disable = v1.Enable, v1.Disable
		switch v1.Default {
		case "none":
		case "all":
			sel.all = true
		default:
			sel.base = v2Default
		}
		written = d.obj(m, "linters-settings")
		settings = p.v1KnownSettings(written, source)
	}
	sev := d.obj(m, "severity")
	def := d.str(sev, "default")
	if def == "" {
		def = d.str(sev, "default-severity")
	}
	linterLevel := map[string]string{}
	var sevRules []map[string]any
	for _, r := range d.list(sev, "rules") {
		if rm, ok := r.(map[string]any); ok {
			sevRules = append(sevRules, rm)
		}
	}
	p.severityRules(d, sev, sevRules, v2, source)
	for _, r := range sevRules {
		if r["path"] == nil && r["path-except"] == nil && r["text"] == nil && r["source"] == nil {
			for _, l := range d.strs(r, "linters") {
				linterLevel[l] = levelOf(d.str(r, "severity"))
			}
		}
	}
	level := func(l string) string {
		if v, ok := linterLevel[l]; ok {
			return v
		}
		return levelOf(def)
	}
	applied := map[string]string{}
	p.applied = applied
	handled := map[string]bool{"typecheck": true}
	if v2 {
		rejectTypecheck(d, linters)
	}
	use := func(linter, rule string, st Status, note string) {
		handled[linter] = true
		p.add(source, linter, rule, st, note)
		p.enable(rule, level(linter))
		applied[linter] = rule
	}
	if sel.on("gochecknoinits") {
		use("gochecknoinits", "no-init", Migrated, "")
	}
	if sel.on("depguard") {
		s := d.obj(settings, "depguard")
		if v2 || s["rules"] != nil || s["packages"] == nil {
			p.importPolicy(d, s, d.obj(m, "run"), use)
		} else {
			p.depguard(d, s, use)
		}
	}
	if sel.on("lll") {
		p.lll(d, d.obj(settings, "lll"), use)
	}
	if sel.on("dogsled") {
		p.dogsled(d, d.obj(settings, "dogsled"), use)
	}
	if sel.on("nonamedreturns") {
		p.nonamedreturns(d, d.obj(settings, "nonamedreturns"), use)
	}
	if sel.on("grouper") {
		p.grouper(d, d.obj(settings, "grouper"), use)
	}
	if sel.on("goheader") {
		p.goheader(d, d.obj(settings, "goheader"), use)
	}
	if sel.on("govet") && p.govet(d, d.obj(settings, "govet"), source) {
		handled["govet"] = true
	}
	if sel.on("staticcheck") {
		p.staticcheckFamilies(d, settings, source, v2, handled)
	}
	if sel.on("nolintlint") {
		p.nolintlint(d, d.obj(settings, "nolintlint"), use)
	}
	for _, name := range typedapi.Hosted() {
		if sel.on(name) && !handled[name] {
			if why := hostedKept(name, d.obj(settings, name), m, sel); why != "" {
				p.add(source, name, "", Unsupported, why)
				p.delegate = append(p.delegate, name)
				handled[name] = true
				continue
			}
			st, note := Migrated, ""
			s := d.obj(settings, name)
			if name == "exhaustruct_v5" {
				why, delegated := exhaustructV5Kept(v2, slices.Contains(named, name) || written[name] != nil, d.flagStrict(linters, "enable-all"), s)
				if delegated {
					p.add(source, name, "", Unsupported, why)
					p.delegate = append(p.delegate, name)
				}
				if why != "" {
					handled[name] = true
					continue
				}
			}
			if name == "gosmopolitan" {
				p.gosmopolitan(d, s)
			} else if len(s) > 0 {
				if v2 && name == "forbidigo" {
					d.forbidigoV2(s)
				}
				st, note = p.hostSettings(d, name, s)
			}
			p.useTyped(source, name, []string{name}, st, note)
			handled[name] = true
		}
	}
	formatters := d.strs(d.obj(m, "formatters"), "enable")
	if !v2 {
		formatters = v1.Formatters
	}
	for _, n := range formatters {
		note := "formatter: delegated to golangci-lint, which reports unformatted files; vxfmt formats with it"
		if n == "gofmt" || n == "goimports" {
			note = "formatter: vxc lint runs it natively through vxfmt; vxlint alone delegates it to golangci-lint"
		}
		p.add(source, n, "", Unsupported, note)
		p.delegate = append(p.delegate, n)
		handled[n] = true
	}
	for _, n := range sel.names() {
		if !handled[n] {
			p.add(source, n, "", Unsupported, "keep running golangci-lint for it")
			p.delegate = append(p.delegate, n)
		}
	}
	if sel.all {
		p.add(source, "(every other linter)", "", Unsupported, "enable-all or default all turns on linters vxlint does not have")
	}
	issues := d.obj(m, "issues")
	if !golangciFlag(d, issues, "uniq-by-line") {
		p.noUniq = true
		p.add(source, "issues.uniq-by-line", "", Migrated, "written as uniq-by-line: false")
	}
	if output := d.obj(m, "output"); !v2 && !golangciFlag(d, output, "uniq-by-line") {
		p.noUniq = true
		p.add(source, "output.uniq-by-line", "", Migrated, "written as uniq-by-line: false")
	}
	p.maxSameIssues(issues, source)
	p.maxPerLinter(issues, source)
	p.newCodeKeys(d, issues, source)
	p.messageFilters(d, issues, source)
	p.severityEntries(d, sev, sevRules, v2, applied)
	p.exclusions(d, m, v2, source, applied)
	if run := d.obj(m, "run"); run != nil {
		if !golangciFlag(d, run, "tests") {
			p.addExclude("**/*_test.go")
		}
		if tags := d.strs(run, "build-tags"); len(tags) > 0 {
			p.buildTags = tags
			p.add(source, "run.build-tags", "", Migrated, "written as build-tags")
		}
		for _, k := range []string{"skip-dirs", "skip-files"} {
			p.excludeRegexes(d.strs(run, k), source, k)
		}
	}
	return kind
}

func (p *plan) maxSameIssues(issues map[string]any, source string) {
	n, set := 3, false
	switch v := issues["max-same-issues"].(type) {
	case int:
		n, set = v, true
	case int64:
		n, set = int(v), true
	case float64:
		n, set = int(v), true
	}
	if n < 0 {
		return
	}
	p.maxSame = &n
	if set {
		p.add(source, "issues.max-same-issues", "", Migrated, "written as max-same-issues")
	}
}

func (p *plan) maxPerLinter(issues map[string]any, source string) {
	n, set := 50, false
	switch v := issues["max-issues-per-linter"].(type) {
	case int:
		n, set = v, true
	case int64:
		n, set = int(v), true
	case float64:
		n, set = int(v), true
	}
	if n < 0 {
		return
	}
	p.maxPer = &n
	if set {
		p.add(source, "issues.max-issues-per-linter", "", Migrated, "written as max-issues-per-linter")
	}
}

const defaultExcludedDirs = `(^|/)(vendor|third_party|testdata|examples|Godeps|builtin)($|/)`

func (p *plan) excludeRegexes(res []string, source, key string) {
	for _, re := range res {
		if _, err := regexp.Compile(re); err != nil {
			p.add(source, key, "", Unsupported, "regular expression "+re+" does not compile: "+err.Error())
			continue
		}
		p.addExcludeRegexp(re)
	}
}

func (p *plan) exclusions(d *doc, m map[string]any, v2 bool, source string, applied map[string]string) {
	var rs []any
	var presets []string
	var foldCase bool
	if v2 {
		ex := d.obj(d.obj(m, "linters"), "exclusions")
		p.excludeRegexes(d.strs(ex, "paths"), source, "exclusions.paths")
		p.exclusionKeys(d, ex, source)
		rs = d.list(ex, "rules")
		presets = d.strs(ex, "presets")
		p.formatterExclusions(d, d.obj(m, "formatters"), source)
	} else {
		le := d.obj(d.obj(m, "linters"), "exclusions")
		if le["paths-except"] != nil {
			p.add(source, "linters.exclusions.paths-except", "", Unsupported, "golangci-lint 1.64 does not apply it to a v1 file")
		}
		if le["warn-unused"] != nil {
			d.flag(le, "warn-unused")
			p.add(source, "linters.exclusions.warn-unused", "", Unsupported, "golangci-lint 1.64 prints a warning for an unused exclusion; vxlint does not")
		}
		p.excludeRegexes(d.strs(le, "paths"), source, "linters.exclusions.paths")
		issues := d.obj(m, "issues")
		p.excludeRegexes(d.strs(issues, "exclude-dirs"), source, "exclude-dirs")
		p.excludeRegexes(d.strs(issues, "exclude-files"), source, "exclude-files")
		if flagOr(d, issues, "exclude-dirs-use-default", true) {
			p.addExcludeRegexp(defaultExcludedDirs)
		}
		rs = slices.Concat(d.list(issues, "exclude-rules"), d.list(le, "rules"))
		foldCase = !d.flagStrict(issues, "exclude-case-sensitive")
		if issues["exclude-case-sensitive"] != nil {
			p.add(source, "issues.exclude-case-sensitive", "", Migrated, "text and source of exclusion rules are case-insensitive unless it is true")
		}
		p.v1Presets(d, issues, source, applied)
	}
	for i, r := range rs {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		ex, err := exclusionOf(d, rm, applied)
		if err != nil {
			if d.err == nil {
				d.err = fmt.Errorf("%s: error in exclude rule #%d: %w", d.path, i, err)
			}
			continue
		}
		if foldCase {
			ex.Text, ex.Source = caseInsensitive(ex.Text), caseInsensitive(ex.Source)
		}
		p.drops = append(p.drops, ex)
	}
	p.presets(d, presets, applied)
}

func caseInsensitive(re string) string {
	if re == "" {
		return ""
	}
	return "(?i)" + re
}

func exclusionFields(d *doc, rm map[string]any, applied map[string]string) outExclusion {
	var ex outExclusion
	for _, l := range d.strs(rm, "linters") {
		if r, ok := applied[l]; ok {
			l = r
		}
		ex.Linters = append(ex.Linters, l)
	}
	ex.Path, ex.PathExcept, ex.Text, ex.Source = d.str(rm, "path"), d.str(rm, "path-except"), d.str(rm, "text"), d.str(rm, "source")
	return ex
}

func exclusionOf(d *doc, rm map[string]any, applied map[string]string) (outExclusion, error) {
	ex := exclusionFields(d, rm, applied)
	set := 0
	for _, v := range []string{ex.Path + ex.PathExcept, ex.Text, ex.Source} {
		if v != "" {
			set++
		}
	}
	if len(ex.Linters) > 0 {
		set++
	}
	if set < 2 {
		return ex, errors.New("at least 2 of (text, source, path[-except], linters) should be set")
	}
	if ex.Path != "" && ex.PathExcept != "" {
		return ex, errors.New("path and path-except should not be set at the same time")
	}
	for _, e := range []struct{ name, re string }{{"path", ex.Path}, {"path-except", ex.PathExcept}, {"text", ex.Text}, {"source", ex.Source}} {
		if _, err := regexp.Compile(e.re); err != nil {
			return ex, fmt.Errorf("invalid %s regex: %w", e.name, err)
		}
	}
	return ex, nil
}

func (p *plan) depguard(d *doc, s map[string]any, use func(string, string, Status, string)) {
	var notes []string
	p.denyOn = true
	rs := d.obj(s, "rules")
	names := make([]string, 0, len(rs))
	for n := range rs {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		rm, ok := rs[n].(map[string]any)
		if !ok {
			d.fail(n, "a mapping")
			continue
		}
		l := denyList{name: n, files: "all"}
		var rest []string
		l.files, l.skipDirs, rest = depguardFiles(d.strs(rm, "files"))
		for _, r := range rest {
			notes = append(notes, "rule "+n+": the files filter "+r+" is not supported, so the list applies to the files of the other filters")
		}
		if len(d.strs(rm, "allow")) > 0 {
			notes = append(notes, "rule "+n+": the allow list is not migrated, vxlint only denies what is listed")
		}
		for _, e := range d.list(rm, "deny") {
			if em, ok := e.(map[string]any); ok {
				l.deny = append(l.deny, denied{d.str(em, "pkg"), d.str(em, "desc")})
			}
		}
		if len(l.deny) > 0 {
			p.deny = append(p.deny, l)
		}
	}
	if pk := d.strs(s, "packages"); len(pk) > 0 {
		l := denyList{name: "legacy", files: "all"}
		for _, x := range pk {
			l.deny = append(l.deny, denied{x, ""})
		}
		p.deny = append(p.deny, l)
	}
	st := Migrated
	if len(notes) > 0 {
		st = Partial
	}
	use("depguard", "deny-import", st, strings.Join(notes, "; "))
}

func depguardFiles(files []string) (kind string, skip, rest []string) {
	kind = "all"
	for _, f := range files {
		neg := strings.HasPrefix(f, "!")
		g := strings.TrimPrefix(f, "!")
		switch {
		case g == "$all":
		case (g == "$test" || g == "**/*_test.go") && neg:
			kind = "sources"
		case g == "$test" || g == "**/*_test.go":
			kind = "tests"
		case neg && strings.HasPrefix(g, "**/") && (strings.HasSuffix(g, "/**") || strings.HasSuffix(g, "/*")):
			dir := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(g, "**/"), "/**"), "/*")
			if dir == "" || strings.ContainsAny(dir, "*/") {
				rest = append(rest, f)
			} else {
				skip = append(skip, dir)
			}
		default:
			rest = append(rest, f)
		}
	}
	return
}

func (p *plan) hostSettings(d *doc, name string, s map[string]any) (Status, string) {
	if name == "gocritic" {
		s = p.ruleguardPaths(s)
	}
	if !typedapi.TakesSettings(name) {
		return Partial, "runs with golangci-lint's default settings; its settings are not read yet"
	}
	if p.v1 {
		s = v1Settings(name, s)
	}
	kept, dropped, err := typedapi.WithoutUnknownKeys(name, s)
	if len(dropped) > 0 {
		s = kept
	}
	if err != nil {
		if te, ok := errors.AsType[*typedapi.TypeError](err); ok {
			d.failf(name, "%s", strings.Join(te.Messages, "\n* "))
			return Partial, err.Error()
		}
		if _, ok := errors.AsType[*typedapi.UnknownKeyError](err); ok {
			return Partial, "runs with golangci-lint's default settings: " + err.Error()
		}
		d.failf(name, "%s", err)
		return Partial, err.Error()
	}
	if p.typedOpts == nil {
		p.typedOpts = map[string]map[string]any{}
	}
	if len(s) > 0 {
		p.typedOpts[name] = s
	}
	return p.droppedStatus(name, dropped)
}

func (p *plan) ruleguardPaths(s map[string]any) map[string]any {
	checkers, _ := s["settings"].(map[string]any)
	for ck, cv := range checkers {
		params, _ := cv.(map[string]any)
		if !strings.EqualFold(ck, "ruleguard") || params == nil {
			continue
		}
		for pk, pv := range params {
			if v, ok := pv.(string); ok && strings.EqualFold(pk, "rules") && strings.Contains(v, "${") {
				params[pk] = p.expandPaths(v)
			}
		}
	}
	return s
}

func (p *plan) expandPaths(v string) string {
	return strings.NewReplacer("${config-path}", filepath.ToSlash(p.cfgDir), "${base-path}", filepath.ToSlash(p.basePath())).Replace(v)
}

func (p *plan) basePath() string {
	switch p.pathMode {
	case "gomod":
		return p.modRoot
	case "gitroot":
		return gitRoot(p.cfgDir)
	case "wd":
		return "."
	}
	return p.cfgDir
}

func gitRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

func exhaustructV5Kept(v2, named, enableAll bool, s map[string]any) (string, bool) {
	why := exhaustructV5Delegated(v2 || (!named && enableAll), s)
	return why, why != "" && (v2 || named)
}

func exhaustructV5Delegated(v2 bool, s map[string]any) string {
	if !v2 {
		return "a golangci-lint v2 linter: keep running golangci-lint for a v1 configuration that names it"
	}
	kept, _, err := typedapi.WithoutUnknownKeys("exhaustruct_v5", s)
	if err != nil {
		return "golangci-lint refuses these settings: " + err.Error()
	}
	for _, key := range []string{"enforce-patterns", "ignore-patterns", "optional-patterns", "allow-empty-patterns"} {
		v, ok := kept[key]
		if !ok {
			continue
		}
		patterns, err := typedapi.DecodeSettings[typedapi.ExhaustructV5Settings]("exhaustruct_v5", map[string]any{key: v})
		if err != nil {
			return "golangci-lint refuses these settings: " + err.Error()
		}
		for _, p := range slices.Concat(patterns.EnforcePatterns, patterns.IgnorePatterns, patterns.OptionalPatterns, patterns.AllowEmptyPatterns) {
			if _, err := regexp.Compile(p); p == "" || err != nil {
				return "golangci-lint refuses the pattern " + strconv.Quote(p) + " of " + key + " with its own configuration error"
			}
		}
	}
	return ""
}

func (p *plan) staticcheckFamilies(d *doc, settings map[string]any, source string, v2 bool, handled map[string]bool) {
	s := d.obj(settings, "staticcheck")
	if !v2 {
		s = golangcisettings.MigratedStaticcheck(settings)
		handled["gosimple"], handled["stylecheck"] = true, true
	}
	handled["staticcheck"] = true
	p.staticcheckSettings(s)
	p.useTyped(source, "staticcheck", staticcheckChecks(staticcheckListed(d, s)), Migrated, "")
	p.onlyNegations(source, "staticcheck", d.strs(s, "checks"))
}

func (p *plan) messageFilters(d *doc, issues map[string]any, source string) {
	patterns := d.strs(issues, "exclude")
	if len(patterns) == 0 {
		return
	}
	fold := !d.flagStrict(issues, "exclude-case-sensitive")
	for i, re := range patterns {
		if fold {
			re = caseInsensitive(re)
		}
		if _, err := regexp.Compile(re); err != nil {
			if d.err == nil {
				d.err = fmt.Errorf("%s: error in exclude pattern #%d: invalid regex: %w", d.path, i, err)
			}
			continue
		}
		p.drops = append(p.drops, outExclusion{Text: re})
	}
	p.add(source, "issues.exclude", "", Migrated, "written as text exclusions for every linter")
}
