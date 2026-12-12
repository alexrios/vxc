package app

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/versatile-sh/vxc/test/build"
)

func splitQuoted(s string) ([]string, bool) {
	var out []string
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		if s == "" {
			return out, true
		}
		if q := s[0]; q == '"' || q == '\'' {
			end := strings.IndexByte(s[1:], q)
			if end < 0 {
				return nil, false
			}
			out = append(out, s[1:1+end])
			s = s[2+end:]
			continue
		}
		end := strings.IndexFunc(s, unicode.IsSpace)
		if end < 0 {
			end = len(s)
		}
		if strings.ContainsAny(s[:end], `"'`) {
			return nil, false
		}
		out = append(out, s[:end])
		s = s[end:]
	}
}

func joinedFlags(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, has := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if takes, _ := goTestFlag(name); !has && takes && strings.HasPrefix(a, "-") && i+1 < len(args) {
			a += "=" + args[i+1]
			i++
		}
		out = append(out, a)
	}
	return out
}

func nativeInstrument(goflags string, cmdline []string, dir string, cmdPkgs []string, stripped bool) (build.Instrument, bool) {
	in := build.Instrument{Cwd: dir, Cmdline: cmdPkgs, KeepDebug: !stripped, Vet: defaultVet()}
	env, ok := splitQuoted(goflags)
	if !ok {
		return in, false
	}
	for i, f := range append(env, joinedFlags(cmdline)...) {
		if !strings.HasPrefix(f, "-") {
			return in, false
		}
		name, val, has := strings.Cut(strings.TrimLeft(f, "-"), "=")
		if !applyBuildFlag(&in, name, val, has, dir, i < len(env)) {
			return in, false
		}
	}
	return in, true
}

func applyBuildFlag(in *build.Instrument, name, val string, has bool, dir string, fromEnv bool) bool {
	switch name {
	case "tags":
		in.Tags = strings.FieldsFunc(val, func(r rune) bool { return r == ',' || r == ' ' })
		return has
	case "race", "trimpath":
		b, ok := boolValue(val)
		if has && val == "" || !ok {
			return false
		}
		if name == "race" {
			in.Race = b
		} else {
			in.Trimpath = b
		}
		return true
	case "vet":
		in.Vet = vetSetting(val)
		return has
	case "gcflags":
		in.Gcflags = append(in.Gcflags, val)
	case "asmflags":
		in.Asmflags = append(in.Asmflags, val)
	case "ldflags":
		in.Ldflags = append(in.Ldflags, val)
	case "pgo":
		in.PGO = pgoSetting(val, dir)
	case "buildvcs":
		in.VCS = val != "false" && val != "auto"
		return fromEnv
	case "modcacherw":
		return fromEnv
	default:
		_, test := goTestFlags()[name]
		return test
	}
	return has
}

func defaultVet() *build.Vet {
	flags := make([]string, len(goTestVet))
	for i, a := range goTestVet {
		flags[i] = "-" + a
	}
	return &build.Vet{Flags: flags}
}

func vetSetting(val string) *build.Vet {
	switch val {
	case "":
		return defaultVet()
	case "off":
		return nil
	case "all":
		return &build.Vet{Explicit: true}
	}
	v := &build.Vet{Explicit: true}
	for a := range strings.SplitSeq(val, ",") {
		v.Flags = append(v.Flags, "-"+a)
	}
	return v
}

func pgoSetting(val, dir string) string {
	switch {
	case val == "auto":
		return ""
	case val == "off" || val == "" || filepath.IsAbs(val):
		return val
	}
	return filepath.Join(dir, val)
}
