package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func Pos202Name(root string) error {
	return filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		fmt.Println(info.Name())
		return nil
	})
}

func Pos202Unnamed(root string) error {
	return filepath.Walk(root, func(string, os.FileInfo, error) error {
		return nil
	})
}

func Pos202Mode(root string) error {
	return filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() {
			fmt.Println(p)
		}
		return nil
	})
}

func visit(string, os.FileInfo, error) error { return nil }

func Pos202Named(root string) error {
	return filepath.Walk(root, visit)
}

func Neg202WalkDir(root string) error {
	return filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		return err
	})
}

func Pos203Range(files []string) {
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		defer fh.Close()
	}
}

func Pos203Unlock(mus []*sync.Mutex) {
	for _, mu := range mus {
		mu.Lock()
		defer mu.Unlock()
	}
}

func Neg203Restore(flags []*bool) {
	for _, f := range flags {
		*f = true
		defer func() { *f = false }()
	}
}

func Neg203Wrapped(files []string) {
	for _, f := range files {
		func() {
			fh, err := os.Open(f)
			if err != nil {
				return
			}
			defer fh.Close()
		}()
	}
}

func Neg203Outside(f string) {
	fh, err := os.Open(f)
	if err != nil {
		return
	}
	defer fh.Close()
	for i := 0; i < 3; i++ {
		fmt.Println(i)
	}
}

func Pos204Var(parts []string) string {
	var s string
	for _, p := range parts {
		s += p
	}
	return s
}

func Pos204Define(parts []string) string {
	s := ""
	for i := 0; i < len(parts); i++ {
		s += parts[i] + ","
	}
	return s
}

func Pos204Assign(parts []string) string {
	s := "x" + "y"
	for _, p := range parts {
		s = s + p
	}
	return s
}

func Neg204Outside() string {
	s := ""
	s += "a"
	s += "b"
	return s
}

func Neg204Builder(parts []string) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p)
	}
	return b.String()
}

func Neg204LoopLocal(parts []string) []string {
	var out []string
	for _, p := range parts {
		s := ""
		s += p
		out = append(out, s)
	}
	return out
}

func Neg204Ints(n int) int {
	total := 0
	for i := 0; i < n; i++ {
		total += i
	}
	return total
}

func Neg204Unknown(parts []string) string {
	s := fmt.Sprint(len(parts))
	for _, p := range parts {
		s += p
	}
	return s
}

func Pos205Int(n int) string {
	return fmt.Sprintf("%d", n)
}

func Pos205Str(s string) string {
	return fmt.Sprintf("%s", s)
}

func Neg205Two(a, b int) string {
	return fmt.Sprintf("%d-%d", a, b)
}

func Neg205Prefix(n int) string {
	return fmt.Sprintf("id=%d", n)
}

func Neg205Quote(s string) string {
	return fmt.Sprintf("%q", s)
}

func Neg205Value(v any) string {
	return fmt.Sprintf("%v", v)
}

func Neg205Variadic(args []any) string {
	return fmt.Sprintf("%d", args...)
}

func Neg205Slice(paths []string) string {
	return fmt.Sprintf("%s", paths)
}

func Neg205Named(v time.Duration) string {
	return fmt.Sprintf("%d", v)
}

func Neg205Deref(p *uint16) string {
	return fmt.Sprintf("%d", *p)
}

func Neg205Field(o struct{ paths []string }) string {
	return fmt.Sprintf("%s", o.paths)
}

func Neg205Bytes(b []byte) string {
	return fmt.Sprintf("%s", b)
}

func Pos205Len(s []string) string {
	return fmt.Sprintf("%d", len(s))
}

func Pos205Derived(a int) string {
	b := a + 1
	return fmt.Sprintf("%d", b)
}

func Pos205Err(err error) string {
	return fmt.Sprintf("%s", err.Error())
}

func Neg204BreakAfter(diff []string) string {
	fix := "fix"
	for _, d := range diff {
		if strings.HasPrefix(d, "tool:") {
			fix += "; tool"
			break
		}
	}
	return fix
}

func Neg204BreakAfterIf(diff []string) string {
	fix := "fix"
	for _, d := range diff {
		if d != "" {
			fix += d
		}
		break
	}
	return fix
}

func Neg204ReturnAfter(diff []string) string {
	fix := "fix"
	for _, d := range diff {
		fix += d
		return fix
	}
	return fix
}

func Neg204LiteralRange() string {
	out := ""
	for _, name := range []string{"a", "b"} {
		out += name + ";"
	}
	return out
}

func Neg204SmallRange() string {
	src := ""
	for i := range 6 {
		src += fmt.Sprint(i)
	}
	return src
}

func Neg204SmallCounted() string {
	src := ""
	for i := 0; i < 6; i++ {
		src += fmt.Sprint(i)
	}
	return src
}

func Pos204BreakBefore(parts []string) string {
	s := ""
	for _, p := range parts {
		if p == "" {
			break
		}
		s += p
	}
	return s
}

func Pos204ContinueBetween(parts []string) string {
	s := ""
	for _, p := range parts {
		s += p
		if p == "" {
			continue
		}
		break
	}
	return s
}

func Pos204SwitchBreak(parts []string) string {
	s := ""
	for _, p := range parts {
		switch p {
		case "a":
			s += p
			break
		}
	}
	return s
}

func Pos204NestedOuter(rows [][]string) string {
	s := ""
	for _, row := range rows {
		for _, p := range row {
			s += p
			break
		}
	}
	return s
}

func Pos204LargeRange(n int) string {
	s := ""
	for i := range 1000 {
		s += fmt.Sprint(i)
	}
	return s
}

func Pos204LargeCounted() string {
	s := ""
	for i := 0; i < 1000; i++ {
		s += fmt.Sprint(i)
	}
	return s
}

func Neg203ReturnAfter(names []string) error {
	for _, n := range names {
		fh, err := os.Open(n)
		if err != nil {
			return err
		}
		defer fh.Close()
		_, err = fh.Stat()
		return err
	}
	return nil
}

func Neg203BreakAfter(names []string) {
	for _, n := range names {
		fh, err := os.Open(n)
		if err != nil {
			break
		}
		defer fh.Close()
		break
	}
}

func Pos203ContinueBeforeReturn(names []string) error {
	for _, n := range names {
		fh, err := os.Open(n)
		if err != nil {
			return err
		}
		defer fh.Close()
		if n == "" {
			continue
		}
		return nil
	}
	return nil
}

func Pos203NestedLoopReturn(groups [][]string) error {
	for _, g := range groups {
		for _, n := range g {
			fh, err := os.Open(n)
			if err != nil {
				return err
			}
			defer fh.Close()
		}
	}
	return nil
}
