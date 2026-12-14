package perf

import "github.com/versatile-sh/vxc/audit/report"

type rule struct {
	id       string
	name     string
	severity report.Severity
	message  string
	hint     string
	why      string
	doc      string
}

var (
	ruleCompilePerCall = rule{
		id:       "VXA200",
		name:     "regexp-compile-per-call",
		severity: report.Warning,
		message:  "regexp with a constant pattern is compiled on every call of the function",
		hint:     "hoist the compile to a package-level var",
		why:      "regexp compilation parses and builds a program each time; a package-level var compiles once at start-up",
		doc:      "regexp.MustCompile, Compile or MustCompilePOSIX with a constant pattern inside a function body other than init. Decided from syntax alone: a call in a test function body outside a loop, behind sync.Once or assigned with = (lazy cache) is not reported.",
	}
	ruleLiteralRegexp = rule{
		id:       "VXA201",
		name:     "literal-regexp",
		severity: report.Warning,
		message:  "regexp pattern is a plain literal: the regexp engine adds no value",
		hint:     "use strings.Contains, strings.HasPrefix, strings.HasSuffix or strings.ReplaceAll",
		why:      "a literal pattern, with at most a ^ prefix and a $ suffix, matches exactly what a strings function matches, without the regexp engine",
		doc:      "A regexp whose constant pattern parses (regexp/syntax) as a literal or an anchored literal, used with MatchString, FindString or ReplaceAllString. Decided from syntax alone: a variable counts only when declared in the same file and never reassigned in the package.",
	}
	ruleWalkLstat = rule{
		id:       "VXA202",
		name:     "walk-lstat",
		severity: report.Warning,
		message:  "filepath.Walk calls Lstat on every entry",
		hint:     "use filepath.WalkDir, which hands the callback a fs.DirEntry without a stat",
		why:      "filepath.Walk stats every file to build a FileInfo; filepath.WalkDir reads directory entries and stats nothing",
		doc:      "Any call of filepath.Walk. Decided from syntax alone: the patch is offered only when the callback is a literal that uses its FileInfo solely through Name and IsDir.",
	}
	ruleDeferInLoop = rule{
		id:       "VXA203",
		name:     "defer-in-loop",
		severity: report.Warning,
		message:  "defer inside a loop runs only when the function returns: resources pile up until then",
		hint:     "move the loop body into a function so each iteration releases its resource, or close explicitly",
		why:      "deferred calls accumulate for every iteration and hold their resources until the surrounding function returns",
		doc:      "A deferred release (Close, Unlock, RUnlock, Done, Stop, Release, Rollback, Cancel, or a cancel func) in the body of a for or range statement, not inside a function literal. Decided from syntax alone; deferred state restores are left alone, and so is a defer followed on every path of the iteration by a return or break.",
	}
	ruleConcatInLoop = rule{
		id:       "VXA204",
		name:     "string-concat-in-loop",
		severity: report.Warning,
		message:  "string built with += in a loop copies the whole string on every iteration",
		hint:     "append to a strings.Builder and call String once after the loop",
		why:      "each concatenation allocates a new string and copies the previous one, so the cost grows with the square of the length",
		doc:      "s += x or s = s + x in a loop where s is declared before the loop as var s string or with a string literal. Decided from syntax alone: not reported when every path of the iteration goes on to a break or return after the append, nor in a range over a literal or over a constant of at most 16, nor in a counted loop with literal bounds up to 16.",
	}
	ruleSprintfSimple = rule{
		id:       "VXA205",
		name:     "sprintf-simple",
		severity: report.Info,
		message:  "fmt.Sprintf with a single %d or %s verb does format parsing for a plain conversion",
		hint:     "for %d use strconv.Itoa (or FormatInt for other integer types); for %s use the string itself",
		why:      "Sprintf parses the format and boxes its argument; a direct conversion does neither",
		doc:      "fmt.Sprintf(\"%d\", x) or fmt.Sprintf(\"%s\", x), exactly those forms. Decided from syntax alone: without types the rewrite is a suggestion, never a patch.",
	}
)

var allRules = []rule{ruleCompilePerCall, ruleLiteralRegexp, ruleWalkLstat, ruleDeferInLoop, ruleConcatInLoop, ruleSprintfSimple}

// RuleInfo documents one rule of the package: its id, name, severity and how it is decided.
type RuleInfo struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Severity report.Severity `json:"severity"`
	Doc      string          `json:"doc"`
}

// Rules lists the rules of the package in id order.
func Rules() []RuleInfo {
	out := make([]RuleInfo, 0, len(allRules))
	for _, r := range allRules {
		out = append(out, RuleInfo{ID: r.id, Name: r.name, Severity: r.severity, Doc: r.doc})
	}
	return out
}
