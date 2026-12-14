package gocache

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

const defaultCFlags = "-O2 -g"

// CgoEnv carries the C toolchain facts that enter the action ID of a cgo package.
type CgoEnv struct {
	Environ                                     []string
	ToolID                                      string
	CC, CXX, FC                                 []string
	CPPFLAGS, CFLAGS, CXXFLAGS, FFLAGS, LDFLAGS []string

	mu  sync.Mutex
	ids map[string]ccID
}

type ccID struct {
	id  string
	err error
}

func newCgoEnv(ctx context.Context, tools string, ge map[string]string, environ []string) (*CgoEnv, error) {
	id, err := toolID(ctx, tools+"/cgo", "cgo")
	if err != nil {
		return nil, err
	}
	flags := func(key string, def string) []string {
		if v, ok := ge[key]; ok && v != "" {
			return splitFields(v)
		}
		return splitFields(def)
	}
	return &CgoEnv{
		ToolID: id, Environ: environ,
		CC: splitFields(ge["CC"]), CXX: splitFields(ge["CXX"]), FC: splitFields(orDefault(ge["FC"], "gfortran")),
		CPPFLAGS: flags("CGO_CPPFLAGS", ""), CFLAGS: flags("CGO_CFLAGS", defaultCFlags), CXXFLAGS: flags("CGO_CXXFLAGS", defaultCFlags),
		FFLAGS: flags("CGO_FFLAGS", defaultCFlags), LDFLAGS: flags("CGO_LDFLAGS", defaultCFlags),
		ids: map[string]ccID{},
	}, nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func splitFields(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	started := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, started = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if started || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if started || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (c *CgoEnv) compilerID(ctx context.Context, name, language string) (string, error) {
	key := name + "." + language
	c.mu.Lock()
	if v, ok := c.ids[key]; ok {
		c.mu.Unlock()
		return v.id, v.err
	}
	c.mu.Unlock()
	id, err := gccToolID(ctx, c.Environ, name, language)
	c.mu.Lock()
	c.ids[key] = ccID{id, err}
	c.mu.Unlock()
	return id, err
}

func gccToolID(ctx context.Context, environ []string, name, language string) (string, error) {
	cmd := exec.CommandContext(ctx, name, "-###", "-x", language, "-c", "-")
	cmd.Env = append(slicesClone(environ), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w; output: %q", name, err, out)
	}
	var version string
	lines := bytes.Split(out, []byte("\n"))
find:
	for _, l := range lines {
		fields := strings.Fields(string(l))
		for i, f := range fields {
			if strings.HasSuffix(f, ":") {
				break
			}
			if f == "version" && i < len(fields)-1 {
				if n := fields[i+1]; len(n) > 0 && n[0] >= '0' && n[0] <= '9' {
					version = string(l)
					break find
				}
			}
		}
	}
	if version == "" {
		return "", fmt.Errorf("%s: no version in %q", name, out)
	}
	if strings.Contains(version, "experimental") {
		return "", fmt.Errorf("%s: development compiler not supported", name)
	}
	return version, nil
}

func (c *CgoEnv) write(ctx context.Context, h *actionHash, p *Package) error {
	if c == nil {
		return fmt.Errorf("cgo environment not loaded")
	}
	if len(c.CC) == 0 {
		return fmt.Errorf("no C compiler")
	}
	cppflags := append(slicesClone(c.CPPFLAGS), p.CgoCPPFLAGS...)
	cflags := append(slicesClone(c.CFLAGS), p.CgoCFLAGS...)
	cxxflags := append(slicesClone(c.CXXFLAGS), p.CgoCXXFLAGS...)
	fflags := append(slicesClone(c.FFLAGS), p.CgoFFLAGS...)
	ldflags := append(slicesClone(c.LDFLAGS), p.CgoLDFLAGS...)
	h.printf("cgo %q\n", c.ToolID)
	h.printf("CC=%q %q %q %q\n", c.CC, cppflags, cflags, ldflags)
	if id, err := c.compilerID(ctx, c.CC[0], "c"); err == nil {
		h.printf("CC ID=%q\n", id)
	} else {
		h.printf("CC ID ERROR=%q\n", err)
	}
	if len(p.CXXFiles)+len(p.SwigCXXFiles) > 0 {
		h.printf("CXX=%q %q\n", c.CXX, cxxflags)
		if id, err := c.compilerID(ctx, c.CXX[0], "c++"); err == nil {
			h.printf("CXX ID=%q\n", id)
		} else {
			h.printf("CXX ID ERROR=%q\n", err)
		}
	}
	if len(p.FFiles) > 0 {
		h.printf("FC=%q %q\n", c.FC, fflags)
		if id, err := c.compilerID(ctx, c.FC[0], "f95"); err == nil {
			h.printf("FC ID=%q\n", id)
		} else {
			h.printf("FC ID ERROR=%q\n", err)
		}
	}
	return nil
}

func slicesClone(s []string) []string { return append([]string(nil), s...) }
