package selecttest

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func isTestFuncName(name string) bool {
	if name == "TestMain" {
		return false
	}
	for _, prefix := range []string{"Test", "Fuzz", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			r, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(r)
		}
	}
	return false
}

func (s *selector) testDecl(c change, importPath string) bool {
	oldU, newU, ok := s.units(c)
	if !ok {
		return false
	}
	var names []string
	for _, dl := range diffDecls(oldU, newU) {
		d := dl.cur
		if d == nil {
			d = dl.old
		}
		if d.kind == "func" && isTestFuncName(d.names[0]) {
			s.markTest(importPath, d.names[0], "test "+d.names[0]+" changed in "+c.File)
			continue
		}
		if dl.op == "added" {
			if !s.addedTestInert(*d) {
				return s.bail("added " + declLabel(dl))
			}
			continue
		}
		if d.kind == "import" {
			if !s.importDelta(dl) {
				return false
			}
			continue
		}
		next, ok := helperNames(*d)
		if !ok {
			return s.bail(dl.op + " " + declLabel(dl))
		}
		names = append(names, next...)
	}
	return s.testMentions(importPath, c.File, names)
}

func (s *selector) addedTestInert(d decl) bool {
	switch d.kind {
	case "import":
		return s.importsSafe(nil, d.imports)
	case "func", "method", "const", "type":
		return true
	case "var":
		return d.pure
	}
	return false
}

func helperNames(d decl) ([]string, bool) {
	switch d.kind {
	case "func":
		return d.names, d.names[0] != "TestMain"
	case "method", "type":
		return d.names, true
	case "const", "var":
		return d.names, d.pure
	}
	return nil, false
}

func (s *selector) markTest(importPath, name, reason string) {
	key := testKey(importPath, name)
	s.perTest[key] = appendUnique(s.perTest[key], reason)
}

func (s *selector) testMentions(importPath, file string, names []string) bool {
	if len(names) == 0 {
		return true
	}
	idx, ok := s.mentionIndex()
	if !ok {
		return false
	}
	pending := append([]string(nil), names...)
	done := map[string]bool{}
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if done[name] || name == "_" {
			continue
		}
		done[name] = true
		for _, f := range idx.files {
			if !f.test || f.pkg != importPath {
				continue
			}
			for _, d := range f.decls {
				if !d.idents[name] {
					continue
				}
				if d.kind == "func" && isTestFuncName(d.names[0]) {
					s.markTest(importPath, d.names[0], "mentions changed "+name+" in "+file)
					continue
				}
				next, ok := helperNames(d)
				if !ok {
					return s.bail("mentioned by " + d.kind + " " + d.key)
				}
				pending = append(pending, next...)
			}
		}
	}
	return true
}

func (s *selector) importDelta(dl delta) bool {
	var old, cur []string
	if dl.old != nil {
		old = dl.old.imports
	}
	if dl.cur != nil {
		cur = dl.cur.imports
	}
	return s.importsSafe(old, cur)
}
