package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/versatile-sh/vxc/lint/app"
	"github.com/versatile-sh/vxc/lint/app/typedhost"
)

type looseConfigRow struct {
	site, value string
	exit, found int
}

var findingLine = regexp.MustCompile(`(?m)^\S*[A-Za-z_]+\.go:\d+:\d+: `)

func looseConfigPeer(t *testing.T) []looseConfigRow {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "looseconfig", "peer.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []looseConfigRow
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		c := strings.Split(line, "\t")
		exit, err := strconv.Atoi(c[2])
		if err != nil {
			t.Fatal(err)
		}
		found, err := strconv.Atoi(c[3])
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, looseConfigRow{c[0], c[1], exit, found})
	}
	return rows
}

func looseConfigDir(t *testing.T, site, value string) string {
	t.Helper()
	tpl, err := os.ReadFile(filepath.Join("testdata", "looseconfig", site+".yml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.22\n",
		".golangci.yml": strings.ReplaceAll(string(tpl), "@V@", value),
		"a.go":          "package a\n\nimport \"os\"\n\nfunc f() {\n\t_ = os.Remove(\"x\")\n\tos.Remove(\"y\")\n}\n",
		"a_test.go":     "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestX(t *testing.T) { os.Remove(\"z\") }\n",
	})
	return dir
}

func TestBoolAndListSettingsDecodeLooselyAsGolangciLint(t *testing.T) {
	t.Parallel()
	rows := looseConfigPeer(t)
	if len(rows) < 150 {
		t.Fatalf("%d peer rows, want every site and value", len(rows))
	}
	for _, row := range rows {
		t.Run(row.site+"="+row.value, func(t *testing.T) {
			t.Parallel()
			var out, errOut bytes.Buffer
			code := app.Tool{Host: typedhost.Host{}}.Main("vxlint", []string{"-delegate=false", "-no-cache", looseConfigDir(t, row.site, row.value)}, &out, &errOut)
			if code != row.exit {
				t.Fatalf("exit %d, golangci-lint 2.15.0 exits %d\nstdout %s\nstderr %s", code, row.exit, out.String(), errOut.String())
			}
			if got := len(findingLine.FindAllString(out.String(), -1)); got != row.found {
				t.Fatalf("%d findings, golangci-lint 2.15.0 prints %d\n%s", got, row.found, out.String())
			}
		})
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
