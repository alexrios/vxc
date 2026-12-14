package gen

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	probeFileName = "zz_vxaudit_probe_test.go"
	probeTimeout  = 90 * time.Second
)

type row struct {
	G     int      `json:"g"`
	Out   []string `json:"out,omitempty"`
	Lit   bool     `json:"lit"`
	Panic string   `json:"panic,omitempty"`
}

func (r row) same(o row) bool {
	return r.Lit == o.Lit && r.Panic == o.Panic && slices.Equal(r.Out, o.Out)
}

func (r row) usable() bool {
	return r.Lit && r.Panic == ""
}

type probeCall struct {
	plan *fnPlan
	args []string
}

func callExpr(p *fnPlan, args []string) string {
	if p.hasRecv {
		return "(" + args[0] + ")." + strings.TrimPrefix(p.call, "tc.recv.") + "(" + strings.Join(args[1:], ", ") + ")"
	}
	return p.call + "(" + strings.Join(args, ", ") + ")"
}

func probeSource(pkgName string, calls []probeCall) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, probeHeader, pkgName, pkgName)
	for _, c := range calls {
		names := make([]string, len(c.plan.results))
		for i := range names {
			names[i] = "r" + strconv.Itoa(i)
		}
		fmt.Fprintf(&b, "\t{%q, func() []any { %s := %s; return []any{%s} }},\n",
			c.plan.key, strings.Join(names, ", "), callExpr(c.plan, c.args), strings.Join(names, ", "))
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

const probeHeader = `package %s

import (
	vxjson "encoding/json"
	vxfmt "fmt"
	vxos "os"
	vxreflect "reflect"
	vxstrconv "strconv"
	vxstrings "strings"
	vxtesting "testing"
)

type vxauditRow struct {
	G     int      ` + "`json:\"g\"`" + `
	Out   []string ` + "`json:\"out,omitempty\"`" + `
	Lit   bool     ` + "`json:\"lit\"`" + `
	Panic string   ` + "`json:\"panic,omitempty\"`" + `
}

func vxauditWrap(name, lit string) string {
	switch name {
	case "int", "string", "bool", "float64":
		return lit
	}
	return name + "(" + lit + ")"
}

func vxauditLit(v vxreflect.Value) (string, bool) {
	name := vxstrings.ReplaceAll(v.Type().String(), "%s.", "")
	if vxstrings.HasPrefix(name, "struct") {
		return "", false
	}
	switch v.Kind() {
	case vxreflect.Bool:
		return vxauditWrap(name, vxstrconv.FormatBool(v.Bool())), true
	case vxreflect.Int, vxreflect.Int8, vxreflect.Int16, vxreflect.Int32, vxreflect.Int64:
		return vxauditWrap(name, vxstrconv.FormatInt(v.Int(), 10)), true
	case vxreflect.Uint, vxreflect.Uint8, vxreflect.Uint16, vxreflect.Uint32, vxreflect.Uint64:
		return vxauditWrap(name, vxstrconv.FormatUint(v.Uint(), 10)), true
	case vxreflect.Float32, vxreflect.Float64:
		f := v.Float()
		if f-f != 0 {
			return "", false
		}
		bits := 64
		if v.Kind() == vxreflect.Float32 {
			bits = 32
		}
		return vxauditWrap(name, vxstrconv.FormatFloat(f, 'g', -1, bits)), true
	case vxreflect.String:
		return vxauditWrap(name, vxstrconv.Quote(v.String())), true
	case vxreflect.Slice:
		return vxauditSlice(name, v)
	case vxreflect.Struct:
		return vxauditStruct(name, v)
	}
	return "", false
}

func vxauditSlice(name string, v vxreflect.Value) (string, bool) {
	if v.IsNil() {
		return name + "(nil)", true
	}
	parts := make([]string, v.Len())
	for i := range parts {
		lit, ok := vxauditLit(v.Index(i))
		if !ok {
			return "", false
		}
		parts[i] = lit
	}
	return name + "{" + vxstrings.Join(parts, ", ") + "}", true
}

func vxauditStruct(name string, v vxreflect.Value) (string, bool) {
	parts := make([]string, v.NumField())
	for i := range parts {
		lit, ok := vxauditLit(v.Field(i))
		if !ok {
			return "", false
		}
		parts[i] = v.Type().Field(i).Name + ": " + lit
	}
	return name + "{" + vxstrings.Join(parts, ", ") + "}", true
}

func vxauditRun(g int, fn func() []any) (row vxauditRow) {
	row.G = g
	defer func() {
		if r := recover(); r != nil {
			row = vxauditRow{G: g, Panic: vxfmt.Sprint(r)}
		}
	}()
	row.Lit = true
	for _, v := range fn() {
		lit, ok := vxauditLit(vxreflect.ValueOf(v))
		row.Lit = row.Lit && ok
		row.Out = append(row.Out, lit)
	}
	return row
}

func TestVxauditProbe(t *vxtesting.T) {
	path := vxos.Getenv("VXAUDIT_PROBE_OUT")
	if path == "" {
		t.Skip("VXAUDIT_PROBE_OUT is not set")
	}
	only := vxos.Getenv("VXAUDIT_PROBE_ONLY")
	f, err := vxos.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := vxjson.NewEncoder(f)
	for g, c := range vxauditCalls {
		if only == "" || only == c.fn {
			enc.Encode(vxauditRun(g, c.call))
		}
	}
}

var vxauditCalls = []struct {
	fn   string
	call func() []any
}{
`

func runProbe(ctx context.Context, binary, dir, tmp, label string, mutant int, only string) (map[int]row, error) {
	out := filepath.Join(tmp, "probe-"+label+".jsonl")
	env := []string{"VXAUDIT_MUTANT=" + strconv.Itoa(mutant), "VXAUDIT_PROBE_OUT=" + out, "VXAUDIT_PROBE_ONLY=" + only}
	if _, err := runCmd(ctx, dir, env, probeTimeout, binary, "-test.run", "^TestVxauditProbe$", "-test.count=1"); err != nil {
		return nil, fmt.Errorf("probe run: %w", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("probe output: %w", err)
	}
	rows := map[int]row{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for sc.Scan() {
		var r row
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			rows[r.G] = r
		}
	}
	return rows, nil
}
