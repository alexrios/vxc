package typed

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

func archiveOf(headers []string, payload string) string {
	body := strings.Join(headers, "") + "$$B\n" + payload + "\n$$\n"
	name := fmt.Sprintf("%-16s", "__.PKGDEF")
	return "!<arch>\n" + name + fmt.Sprintf("%-12d%-6d%-6d%-8d%-10d`\n", 0, 0, 0, 0o644, len(body)) + body + "tail of the object file"
}

func TestAnExportArchiveYieldsOnlyItsExportDataSection(t *testing.T) {
	for name, headers := range map[string][]string{
		"one line":   {"go object linux amd64 go1.27.3\n"},
		"two lines":  {"go object linux amd64 go1.27.3\n", "build id \"x\"\n"},
		"no headers": nil,
	} {
		r, err := exportReader(strings.NewReader(archiveOf(headers, "uDATA")))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, _ := io.ReadAll(r); string(got) != "uDATA" {
			t.Errorf("%s: read %q", name, got)
		}
	}
}

func TestAnExportFileThatIsNotAnArchiveIsReadWhole(t *testing.T) {
	r, err := exportReader(strings.NewReader("iINDEXED export data"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(r); string(got) != "iINDEXED export data" {
		t.Fatalf("read %q", got)
	}
}

func TestAMalformedExportArchiveIsAnErrorNotAPanic(t *testing.T) {
	valid := archiveOf([]string{"go object linux amd64 go1.27.3\n"}, "uDATA")
	for name, raw := range map[string]string{
		"empty":          "",
		"wrong member":   strings.Replace(valid, "__.PKGDEF", "other.o   ", 1),
		"bad size":       strings.Replace(valid, fmt.Sprintf("%-10d", len(valid)-len("tail of the object file")-68), "xxxxxxxxxx", 1),
		"no section":     strings.Replace(valid, "$$B\n", "$$X\n", 1),
		"size too small": strings.Replace(valid, fmt.Sprintf("%-10d", len(valid)-len("tail of the object file")-68), fmt.Sprintf("%-10d", 3), 1),
		"truncated":      valid[:30],
	} {
		if _, err := exportReader(strings.NewReader(raw)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
