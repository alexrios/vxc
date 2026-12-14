package rules

import (
	"regexp"
	"sync"
)

var pkgLevel = regexp.MustCompile(`^[a-z]+$`)

var metaRe = regexp.MustCompile(`fo+`)

var litRe = regexp.MustCompile(`foo`)

var mutRe = regexp.MustCompile(`foo`)

var initRe *regexp.Regexp

var cached *regexp.Regexp

var once sync.Once

func init() {
	initRe = regexp.MustCompile(`a+`)
	mutRe = regexp.MustCompile(`a+`)
}

func Pos200Simple(s string) bool {
	re := regexp.MustCompile(`^[a-z]+\d$`)
	return re.MatchString(s)
}

func Pos200Loop(items []string) int {
	n := 0
	for _, it := range items {
		re := regexp.MustCompile(`a+b`)
		if re.MatchString(it) {
			n++
		}
	}
	return n
}

func Pos200Return() *regexp.Regexp {
	return regexp.MustCompile(`x+`)
}

func Pos200Posix(s string) bool {
	re := regexp.MustCompilePOSIX(`[a-z]+`)
	return re.MatchString(s)
}

func Pos200Concat(s string) bool {
	re := regexp.MustCompile(`^[a-z]+` + `\d$`)
	return re.MatchString(s)
}

func Neg200Once(s string) bool {
	once.Do(func() {
		cached = regexp.MustCompile(`a+`)
	})
	return cached.MatchString(s)
}

func Neg200Lazy(s string) bool {
	if cached == nil {
		cached = regexp.MustCompile(`a+`)
	}
	return cached.MatchString(s)
}

func Neg200Dynamic(p string) *regexp.Regexp {
	return regexp.MustCompile(p)
}

func Neg200Shadow(regexp interface{ MustCompile(string) int }) int {
	return regexp.MustCompile("a")
}

func Neg200PkgVar(s string) bool {
	return pkgLevel.MatchString(s) && initRe.MatchString(s)
}

func Pos201Contains(s string) bool {
	return regexp.MustCompile(`foo`).MatchString(s)
}

func Pos201Prefix(s string) bool {
	return regexp.MustCompile(`^foo`).MatchString(s)
}

func Pos201Suffix(s string) bool {
	return regexp.MustCompile(`bar$`).MatchString(s)
}

func Pos201Equal(s string) bool {
	return !regexp.MustCompile(`^foo$`).MatchString(s)
}

func Pos201Escaped(s string) bool {
	return regexp.MustCompile(`a\.b`).MatchString(s + "!")
}

func Pos201Find(s string) string {
	return regexp.MustCompile(`foo`).FindString(s)
}

func Pos201Replace(s string) string {
	return regexp.MustCompile(`foo`).ReplaceAllString(s, "bar")
}

func Pos201PkgFunc(s string) bool {
	ok, _ := regexp.MatchString(`foo`, s)
	return ok
}

func Pos201PkgVar(s string) bool {
	return litRe.MatchString(s)
}

func Pos200and201Var(s string) bool {
	re := regexp.MustCompile(`foo`)
	return re.MatchString(s)
}

func Neg201Meta(s string) bool {
	return metaRe.MatchString(s)
}

func Neg201Reassigned(s string) bool {
	return mutRe.MatchString(s)
}

func Pos200NoLitFolded(s string) bool {
	return regexp.MustCompile(`(?i)foo`).MatchString(s)
}

func Pos200NoLitAlt(s string) bool {
	return regexp.MustCompile(`^foo|bar`).MatchString(s)
}

func Pos200NoLitMultiline(s string) bool {
	return regexp.MustCompile(`(?m)^foo`).MatchString(s)
}

func Pos200NoLitClass(s string) bool {
	return regexp.MustCompile(`foo\d`).MatchString(s)
}

func Pos200NoLitDot(s string) bool {
	return regexp.MustCompile(`foo.`).MatchString(s)
}

func Pos200NoLitMiddle(s string) bool {
	return regexp.MustCompile(`a^b`).MatchString(s)
}

func Pos200NoLitPosixAnchor(s string) bool {
	return regexp.MustCompilePOSIX(`^foo`).MatchString(s)
}
