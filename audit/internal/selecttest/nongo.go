package selecttest

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

var enumerators = []string{"ReadDir", "Readdir", "Glob", "Walk"}

func inTestdata(file string) bool {
	for _, seg := range strings.Split(path.Dir(file), "/") {
		if seg == "testdata" {
			return true
		}
	}
	return false
}

func (s *selector) testdataFile(file string) {
	owner, ok := s.containingPkg(path.Dir(file))
	if !ok {
		s.all = appendUnique(s.all, "changed testdata outside any package: "+file)
		return
	}
	reason := "testdata changed: " + file
	s.perPkg[owner] = appendUnique(s.perPkg[owner], reason)
	base := path.Base(file)
	for importPath, text := range s.packageTexts() {
		if importPath != owner && strings.Contains(text, base) {
			s.perPkg[importPath] = appendUnique(s.perPkg[importPath], reason)
		}
	}
}

func (s *selector) nonGoFile(file string) bool {
	for _, p := range s.pkgs {
		if s.embeds(p.Dir, p.EmbedFiles, file) {
			s.dependents(p.ImportPath, "embedded file changed: "+file)
			return true
		}
		if s.embeds(p.Dir, append(append([]string{}, p.TestEmbedFiles...), p.XTestEmbedFiles...), file) {
			s.perPkg[p.ImportPath] = appendUnique(s.perPkg[p.ImportPath], "embedded test file changed: "+file)
			return true
		}
	}
	return s.inert(file)
}

func (s *selector) embeds(dir string, files []string, file string) bool {
	for _, e := range files {
		if rel, err := filepath.Rel(s.dir, filepath.Join(dir, e)); err == nil && filepath.ToSlash(rel) == file {
			return true
		}
	}
	return false
}

func (s *selector) inert(file string) bool {
	base, dir := path.Base(file), path.Dir(file)
	for importPath, text := range s.packageTexts() {
		if strings.Contains(text, base) {
			return false
		}
		if s.enumerates(importPath, dir) {
			return false
		}
	}
	for _, p := range s.pkgs {
		if len(p.EmbedFiles)+len(p.TestEmbedFiles)+len(p.XTestEmbedFiles) > 0 && s.ancestor(p.ImportPath, dir) {
			return false
		}
	}
	return true
}

func (s *selector) enumerates(importPath, dir string) bool {
	text := s.testTexts()[importPath]
	for key, ip := range s.dirPath {
		if ip != importPath {
			continue
		}
		if key == dir {
			return usesEnumeration(text)
		}
		if key == "." || strings.HasPrefix(dir, key+"/") {
			return strings.Contains(text, "Walk")
		}
	}
	return false
}

func (s *selector) ancestor(importPath, dir string) bool {
	for key, ip := range s.dirPath {
		if ip == importPath {
			return key == "." || dir == key || strings.HasPrefix(dir, key+"/")
		}
	}
	return false
}

func usesEnumeration(text string) bool {
	for _, tok := range enumerators {
		if strings.Contains(text, tok) {
			return true
		}
	}
	return false
}

func (s *selector) testTexts() map[string]string {
	if s.tests != nil {
		return s.tests
	}
	s.tests = map[string]string{}
	for _, p := range s.pkgs {
		var b strings.Builder
		for _, group := range [][]string{p.TestGoFiles, p.XTestGoFiles} {
			for _, name := range group {
				if data, err := os.ReadFile(filepath.Join(p.Dir, name)); err == nil {
					b.Write(data)
				}
			}
		}
		s.tests[p.ImportPath] = b.String()
	}
	return s.tests
}

func (s *selector) packageTexts() map[string]string {
	if s.texts != nil {
		return s.texts
	}
	s.texts = map[string]string{}
	for _, p := range s.pkgs {
		var b strings.Builder
		for _, group := range [][]string{p.GoFiles, p.TestGoFiles, p.XTestGoFiles} {
			for _, name := range group {
				if data, err := os.ReadFile(filepath.Join(p.Dir, name)); err == nil {
					b.Write(data)
				}
			}
		}
		s.texts[p.ImportPath] = b.String()
	}
	return s.texts
}
