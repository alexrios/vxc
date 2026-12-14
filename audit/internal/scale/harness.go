package scale

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	probeFile = "zzzz_vxscale_probe_test.go"
	runFile   = "zzzz_vxscale_run_test.go"
)

func probeSource(pkg string, cands []candidate, repeats int, counting bool) string {
	var b strings.Builder
	b.WriteString("package " + pkg + "\n\n")
	b.WriteString(probeHead)
	fmt.Fprintf(&b, "\nconst vxscaleCounting = %t\n\nconst vxscaleInline = %t\n", counting, pkg == "main")
	b.WriteString("\nvar vxscaleTargets = map[string]vxscaleTarget{\n")
	for _, c := range cands {
		fmt.Fprintf(&b, "\t%q: {Fn: %s, Params: %s, Scale: %s, Seed: %d, Count: %t, Accum: %t, Recv: %t, Solo: %t, Alt: %s, AltName: %q, AltSeed: %d},\n", c.id, c.target, goStrings(c.params), goStrings(c.scale), c.seedID, c.site != nil, c.accum, c.recv, c.solo, altTarget(c), c.partner, c.partnerSeed)
	}
	b.WriteString("}\n")
	b.WriteString(strings.ReplaceAll(probeBody, "{{REPEATS}}", strconv.Itoa(repeats)))
	return b.String()
}

func goStrings(s []string) string {
	parts := make([]string, len(s))
	for i, v := range s {
		parts[i] = strconv.Quote(v)
	}
	return "[]string{" + strings.Join(parts, ", ") + "}"
}

type edit struct {
	offset int
	text   string
}

func instrument(src []byte, edits []edit) []byte {
	slices.SortStableFunc(edits, func(a, b edit) int { return b.offset - a.offset })
	out := slices.Clone(src)
	for _, e := range edits {
		out = append(out[:e.offset], append([]byte(e.text), out[e.offset:]...)...)
	}
	return out
}

func writeOverlay(dir, name string, replace map[string]string) (string, error) {
	data, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return "", fmt.Errorf("scale: overlay: %w", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("scale: write overlay: %w", err)
	}
	return path, nil
}

func siteText(id int, s *hitSite) string {
	return fmt.Sprintf("vxscaleHit(%d, %s); ", id, strings.Join(s.args, ", "))
}

func runSource(pkg, importPath string) string {
	return fmt.Sprintf("package %s_test\n\nimport (\n\t\"testing\"\n\n\tvxsubject %q\n)\n\nfunc TestZZZVxScaleRun(t *testing.T) {\n\tvxsubject.VxscaleRun()\n}\n", pkg, importPath)
}

func seedText(c *candidate) string {
	return fmt.Sprintf("vxscaleSeed(%d, %s); ", c.seedID, strings.Join(c.seedArgs, ", "))
}

func altTarget(c candidate) string {
	if c.pair {
		return c.partnerTarget
	}
	return "nil"
}
