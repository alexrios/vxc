package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	oracleTest     = "TestPortedChecksMatchTheHostedOnesOnTestData"
	oracleFindings = "./typed/native/oracle/findings/"
)

func (p *port) rel(name string) string {
	return strings.TrimPrefix(name, p.root+string(filepath.Separator))
}

func (p *port) testdataFiles() []string {
	var files []string
	for _, dir := range []string{filepath.Join(p.target, "testdata"), p.native("testdata", "upstream", p.name)} {
		_ = filepath.WalkDir(dir, func(name string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Ext(name) == ".go" {
				files = append(files, p.rel(name))
			}
			return nil
		})
	}
	return files
}

func (p *port) format() error {
	if _, err := command(p.root, nil, "go", "build", "-o", filepath.Join(p.root, ".bin")+string(filepath.Separator), "./fmt/cmd/vxfmt", "./lint/cmd/vxlint"); err != nil {
		return err
	}
	vxfmt := filepath.Join(p.root, ".bin", "vxfmt")
	if _, err := command(p.root, nil, vxfmt, "-w", p.rel(p.target), p.rel(p.native("native.go")), p.rel(p.oracleTables())); err != nil {
		return err
	}
	if files := p.testdataFiles(); len(files) > 0 {
		if _, err := command(p.root, nil, vxfmt, append([]string{"-w", "-enable", "gofmt"}, files...)...); err != nil {
			p.left("vxfmt cannot format a test data file, which the fmt gate checks: %v", err)
		}
	}
	return nil
}

func (p *port) build() error {
	pkgs := "./typed/native/" + p.name + "/..."
	if _, err := command(p.lint(), nil, "go", "vet", pkgs, "./typed/native/", "./typed/internal/oracletest/"); err != nil {
		return fmt.Errorf("the port does not build or vet: %w", err)
	}
	if _, err := command(p.lint(), nil, "go", "test", "-count=1", pkgs); err != nil {
		p.left("the upstream tests fail in the port: %v", err)
	}
	return nil
}

func (p *port) record() error {
	recorded := p.rel(p.native("testdata", "recorded"))
	out, err := command(p.lint(), nil, "go", "test", "-count=1", "-v", "-run", oracleTest, oracleFindings, "-update")
	compared := regexp.MustCompile(`(?m)^\s*\S+: ` + regexp.QuoteMeta(p.name) + `(\.\S+)?: (\d+) diagnostics compared on its own upstream test data`)
	for _, m := range compared.FindAllStringSubmatch(out, -1) {
		p.note("oracle: %s%s compared %s diagnostics on its own upstream test data", p.name, m[1], m[2])
	}
	if err != nil {
		var fails []string
		for _, line := range strings.Split(out, "\n") {
			if strings.Contains(line, "only hosted:") || strings.Contains(line, "only native:") || strings.Contains(line, "nothing was compared") {
				fails = append(fails, strings.TrimSpace(line))
			}
		}
		p.left("the oracle reports %d differences between the hosted analyzer and the port:\n%s", len(fails), tail(strings.Join(fails, "\n"), 40))
		if len(fails) == 0 {
			p.left("the oracle test fails:\n%s", tail(failures(out), 40))
		}
	} else {
		p.note("oracle: 0 differences")
	}
	stat, err := command(p.root, nil, "git", "diff", "--numstat", "--", recorded)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(stat), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[1] != "0" {
			p.left("the recording %s lost %s lines: only additions are allowed", f[2], f[1])
		}
	}
	if err := p.machineIndependent(recorded); err != nil {
		return err
	}
	if !p.elsewhere {
		return nil
	}
	dir, err := os.MkdirTemp("", "port-linter-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	long := filepath.Join(dir, "a-temporary-directory", "of-another-length")
	if err := os.MkdirAll(long, 0o755); err != nil {
		return err
	}
	if out, err := command(p.lint(), []string{"TMPDIR=" + long}, "go", "test", "-count=1", "-run", oracleTest, oracleFindings); err != nil {
		p.left("a second run of the oracle, under a TMPDIR of another length, fails on the recordings of the first:\n%s", tail(failures(out), 20))
	} else {
		p.note("oracle: the recordings hold under a TMPDIR of another length")
	}
	return nil
}

func failures(out string) string {
	var kept []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, "diagnostics compared") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func (p *port) machineIndependent(recorded string) error {
	diff, err := command(p.root, nil, "git", "diff", "-U0", "--", recorded)
	if err != nil {
		return err
	}
	untracked, err := command(p.root, nil, "git", "ls-files", "--others", "--exclude-standard", "--", recorded)
	if err != nil {
		return err
	}
	text := diff
	for _, name := range strings.Fields(untracked) {
		raw, err := os.ReadFile(filepath.Join(p.root, name))
		if err != nil {
			return err
		}
		text += string(raw)
	}
	home, _ := os.UserHomeDir()
	for _, dir := range []string{os.TempDir(), home} {
		if dir != "" && dir != "/" && strings.Contains(text, dir) {
			p.left("a recording holds the machine path %s", dir)
		}
	}
	return nil
}

func (p *port) generated() error {
	if _, err := command(p.lint(), nil, "go", "test", "-count=1", "./coverage", "-update"); err != nil {
		p.left("go test ./coverage -update fails: %v", err)
	}
	if !p.reports {
		return nil
	}
	if err := tracked(p.root, p.rel(p.target), p.rel(p.native("testdata")), "changes"); err != nil {
		p.left("the benchmark report counts the tests git knows, and the new files could not be marked as intent to add: %v", err)
		return nil
	}
	for _, c := range [][]string{
		{".", "node", "docs/benchmarks/src/verdicts.mjs"},
		{"docs/assets/src", "npm", "ci", "--silent"},
		{".", "node", "docs/benchmarks/src/build-report.mjs"},
	} {
		if _, err := command(filepath.Join(p.root, c[0]), nil, c[1], c[2:]...); err != nil {
			p.left("the benchmark report is not regenerated: %v", err)
			return nil
		}
	}
	return nil
}

func tracked(root string, paths ...string) error {
	_, err := command(root, nil, "git", append([]string{"add", "--intent-to-add", "--"}, paths...)...)
	return err
}

func (p *port) gates() error {
	for _, g := range []struct {
		what string
		dir  string
		args []string
	}{
		{"the registry does not run the native analyzer", p.lint(), []string{"go", "test", "-count=1", "-run", "TestEveryPortedCheckIsRegisteredDirectly|TestNoDefaultRunBuildsStaticchecksOwnIR", "./typed/"}},
		{"package init is over its allocation budget: make the eager package variables lazy", p.lint(), []string{"go", "test", "-count=1", "-run", "TestStartupInitWorkStaysInBudget", "./cmd/vxlint/"}},
		{"the coverage inventory, its lock or NOTICE is not consistent", p.lint(), []string{"go", "test", "-count=1", "-short", "./coverage"}},
		{"vxfmt would change a file of the port", p.root, []string{filepath.Join(p.root, ".bin", "vxfmt"), "-check", p.rel(p.target)}},
		{"vxlint reports findings in the port", p.root, []string{filepath.Join(p.root, ".bin", "vxlint"), "-full-parse", "-config", "vxc.yml", p.rel(p.target)}},
		{"the complexity ceiling is exceeded in the port", p.lint(), []string{"golangci-lint", "run", "--allow-parallel-runners", "-c", filepath.Join(p.root, ".config", "lint", ".golangci-complexity.yml"), "./typed/native/" + p.name + "/..."}},
	} {
		if _, err := command(g.dir, nil, g.args[0], g.args[1:]...); err != nil {
			p.left("%s: %v", g.what, err)
		}
	}
	return nil
}
