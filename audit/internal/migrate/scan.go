package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type ciFile struct {
	rel   string
	lines []string
}

var (
	envLine     = regexp.MustCompile(`\b(GREMLINS_[A-Z0-9_]+)\s*[:=]\s*["']?([^"'\s#]+)`)
	actionLine  = regexp.MustCompile(`uses:\s*([\w.-]+/[\w.-]*(?:gremlins|mutesting|gorgon)[\w.-]*)@`)
	installLine = regexp.MustCompile(`\bgo\s+(install|run)\s+\S*(go-gremlins/gremlins|go-mutesting|aclfe/[Gg]orgon)\S*`)
)

func ciFiles(root string) ([]ciFile, error) {
	var paths []string
	for _, pat := range []string{".github/workflows/*.yml", ".github/workflows/*.yaml", "Makefile", "makefile", "GNUmakefile", "scripts/*.sh"} {
		m, err := filepath.Glob(filepath.Join(root, pat))
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", pat, err)
		}
		paths = append(paths, m...)
	}
	sort.Strings(paths)
	var out []ciFile
	seen := map[string]bool{}
	for _, p := range paths {
		if seen[strings.ToLower(p)] {
			continue
		}
		seen[strings.ToLower(p)] = true
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("scan %s: %w", relTo(root, p), err)
		}
		out = append(out, ciFile{rel: relTo(root, p), lines: strings.Split(string(data), "\n")})
	}
	return out, nil
}

type ciHit struct {
	file string
	line int
	inv  invocation
}

func (f ciFile) hits(p *peer) []ciHit {
	var out []ciHit
	for i, l := range f.lines {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		for _, inv := range findInvocations(l, p.binaries) {
			out = append(out, ciHit{file: f.rel, line: i + 1, inv: inv})
		}
	}
	return out
}

func (f ciFile) envSettings() []setting {
	var out []setting
	for i, l := range f.lines {
		for _, m := range envLine.FindAllStringSubmatch(l, -1) {
			key := gremlinsEnvKey(m[1])
			out = append(out, setting{key: key, values: splitList(key, m[2]), source: fmt.Sprintf("%s:%d", f.rel, i+1)})
		}
	}
	return out
}

func (f ciFile) actions() []Mapping {
	var out []Mapping
	for i, l := range f.lines {
		m := actionLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		out = append(out, Mapping{
			Peer: actionPeer(m[1]), Setting: "uses: " + m[1], Ours: "-", Status: Unsupported,
			Reason: "action steps are not rewritten; replace the step with a run step",
			Source: fmt.Sprintf("%s:%d", f.rel, i+1),
		})
	}
	return out
}

func actionPeer(name string) string {
	switch {
	case strings.Contains(name, "gremlins"):
		return gremlinsPeer.name
	case strings.Contains(name, "mutesting"):
		return mutestingPeer.name
	}
	return gorgonPeer.name
}

func (f ciFile) installs() []string {
	var out []string
	for i, l := range f.lines {
		if installLine.MatchString(l) {
			out = append(out, fmt.Sprintf("%s:%d installs or runs a peer binary; install %s in the pipeline instead", f.rel, i+1, Tool))
		}
	}
	return out
}
