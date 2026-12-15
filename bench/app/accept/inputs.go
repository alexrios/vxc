package accept

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"
	"golang.org/x/mod/modfile"
)

const inputsPolicy = "vxc-accept/inputs/4"

const stepGOMAXPROCS = "4"

var unrecordedGoEnv = []string{"GOGCCFLAGS", "GOTMPDIR"}

var reservedEnv = []string{"PATH", "HOME", "TMPDIR", "GOENV"}

var hostGoVars = []string{"GOROOT", "GOPROXY", "GOSUMDB", "GOCACHE", "GOMODCACHE", "GOPATH", "CGO_ENABLED", "CC", "CXX"}

type execEnv struct {
	environ []string
	shown   []string
}

type sidePlan struct {
	in    Inputs
	base  execEnv
	lint  execEnv
	mode  string
	flags string
}

type hostGo struct {
	root string
	vars map[string]string
	dirs []string
}

func (h *harness) sideTools(ctx context.Context, name string) ([]Tool, error) {
	if name == SideGolangci {
		gl, err := h.golangciTool(ctx)
		if err != nil {
			return nil, err
		}
		return []Tool{gl}, nil
	}
	t, err := h.buildVxc(ctx)
	if err != nil {
		return nil, err
	}
	tools := []Tool{t.vxc, t.vxlint, t.vxfmt}
	if name == SideReadthrough {
		gl, err := h.golangciTool(ctx)
		if err != nil {
			return nil, err
		}
		tools = append(tools, gl)
	}
	return tools, nil
}

func (h *harness) hostGo(ctx context.Context) (hostGo, error) {
	h.hostOnce.Do(func() {
		env := append(h.hostEnv(), "GOTOOLCHAIN=local", "GOFLAGS=", "GOWORK=off")
		out, err := h.outputEnv(ctx, h.root, env, append([]string{"go", "env", "-json"}, hostGoVars...)...)
		if err != nil {
			h.hostErr = err
			return
		}
		vars := map[string]string{}
		if err := json.Unmarshal([]byte(out), &vars); err != nil {
			h.hostErr = fmt.Errorf("go env -json: %w", err)
			return
		}
		root := vars["GOROOT"]
		if !filepath.IsAbs(root) {
			h.hostErr = fmt.Errorf("go env GOROOT is %q, not an absolute directory", root)
			return
		}
		delete(vars, "GOROOT")
		h.host = hostGo{root: root, vars: vars, dirs: hostToolDirs(ctx, env, h.root, root, vars["CC"], vars["CXX"])}
	})
	return h.host, h.hostErr
}

func command(v string) string {
	if f := strings.Fields(v); len(f) > 0 {
		return strings.Trim(f[0], `"'`)
	}
	return ""
}

func progNames(ctx context.Context, env []string, dir, cc string) []string {
	bin, err := lookPath(command(cc), env, dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, prog := range compilerProgs {
		cmd := exec.CommandContext(ctx, bin, "-print-prog-name="+prog)
		cmd.Dir, cmd.Env = dir, env
		if b, err := cmd.Output(); err == nil {
			out = append(out, strings.TrimSpace(string(b)))
		}
	}
	return out
}

var compilerProgs = []string{"as", "ld"}

func hostToolDirs(ctx context.Context, env []string, dir, goroot, cc, cxx string) []string {
	dirs := []string{filepath.Join(goroot, "bin")}
	names := []string{command(cc), command(cxx), "git"}
	if command(cc) != "" {
		names = append(names, progNames(ctx, env, dir, cc)...)
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		p, err := lookPath(name, env, dir)
		if err != nil || !filepath.IsAbs(p) {
			continue
		}
		if d := filepath.Dir(p); !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	return dirs[1:]
}

func (h *harness) pin(gl Tool) (string, error) {
	dir := filepath.Join(h.cache, "pin", gl.SHA256[:12])
	link := filepath.Join(dir, "golangci-lint")
	if t, err := os.Readlink(link); err == nil && t == gl.Path {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, "link-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	next := filepath.Join(tmp, "golangci-lint")
	if err := os.Symlink(gl.Path, next); err != nil {
		return "", err
	}
	return dir, os.Rename(next, link)
}

func (h *harness) stepEnv(r Repo, hg hostGo, path []string, lintCache, flags string) (map[string]string, error) {
	home := filepath.Join(h.cache, "home")
	if err := os.MkdirAll(home, 0o750); err != nil {
		return nil, err
	}
	env := map[string]string{
		"PATH":        strings.Join(slices.Concat(path, []string{filepath.Join(hg.root, "bin")}, hg.dirs), string(os.PathListSeparator)),
		"HOME":        home,
		"TMPDIR":      h.tmpDir(),
		"GOENV":       "off",
		"GOTOOLCHAIN": "local",
		"GOWORK":      "off",
		"GOFLAGS":     "",
		"GOMAXPROCS":  stepGOMAXPROCS,
	}
	for _, k := range hostGoVars[1:] {
		env[k] = hg.vars[k]
	}
	if lintCache != "" {
		env["GOLANGCI_LINT_CACHE"] = lintCache
	}
	for k, v := range r.Env {
		if slices.Contains(reservedEnv, k) {
			return nil, fmt.Errorf("accept/repos.jsonl: %s sets env %s, which the harness sets for every step", r.Repo, k)
		}
		env[k] = v
	}
	if flags != "" {
		env["GOFLAGS"] = flags
	}
	return env, nil
}

func (h *harness) execEnv(env map[string]string) execEnv {
	var e execEnv
	for _, k := range slices.Sorted(maps.Keys(env)) {
		e.environ = append(e.environ, k+"="+env[k])
		e.shown = append(e.shown, k+"="+h.showEnv(k, env[k]))
	}
	return e
}

func (h *harness) plan(ctx context.Context, name string, r Repo) (sidePlan, error) {
	h.begin(name, r)
	name = h.current
	if name != SideGolangci && name != SideReadthrough && name != SideMigrate {
		return sidePlan{}, fmt.Errorf("ACCEPT_SIDE is %q, want %s, %s or %s", name, SideGolangci, SideReadthrough, SideMigrate)
	}
	tools, err := h.sideTools(ctx, name)
	if err != nil {
		return sidePlan{}, err
	}
	hg, err := h.hostGo(ctx)
	if err != nil {
		return sidePlan{}, err
	}
	clone, err := h.clone(ctx, r)
	if err != nil {
		return sidePlan{}, err
	}
	var path []string
	lintCache := ""
	if name != SideMigrate {
		gl := tools[len(tools)-1]
		lintCache = filepath.Join(h.cache, "golangci-cache", gl.SHA256[:12], name)
		if name == SideReadthrough {
			dir, err := h.pin(gl)
			if err != nil {
				return sidePlan{}, err
			}
			path = append(path, dir)
		}
	}
	module := filepath.Join(clone, filepath.FromSlash(r.Dir))
	if err := checkConfig(module, r.Config); err != nil {
		return sidePlan{}, err
	}
	in := Inputs{
		Policy: inputsPolicy, Harness: h.selfSHA, Timeout: stepTimeout.String(), Repo: r.Repo, Commit: r.Commit, Dir: r.Dir,
		Config: r.Config, ConfigVersion: r.ConfigV, Mode: name, Tools: tools,
		Env: map[string][]string{}, GoEnv: map[string]map[string]string{}, Executables: map[string]map[string]string{},
	}
	var why []string
	if h.selfSHA == "" {
		why = append(why, "the vxaccept binary has no sha256")
	}
	why = append(why, h.outsideCommit(ctx, clone)...)
	why = append(why, h.treeSymlinks(ctx, clone)...)
	baseEnv, err := h.stepEnv(r, hg, path, lintCache, "")
	if err != nil {
		return sidePlan{}, err
	}
	lintEnv := baseEnv
	p := sidePlan{}
	cfg := ""
	if r.Config != NoConfig {
		cfg = filepath.Join(module, r.Config)
		if in.ConfigSHA256, err = fileSHA(cfg); err != nil {
			return sidePlan{}, fmt.Errorf("config %s: %w", r.Config, err)
		}
		if name == SideMigrate {
			if p.mode = modulesMode(cfg); p.mode != "" {
				p.flags = withModulesMode(r.Env["GOFLAGS"], p.mode)
				if lintEnv, err = h.stepEnv(r, hg, path, lintCache, p.flags); err != nil {
					return sidePlan{}, err
				}
			}
		}
	}
	p.base, p.lint = h.execEnv(baseEnv), h.execEnv(lintEnv)
	steps := []string{"lint"}
	if name != SideReadthrough {
		steps = append(steps, "fmt")
	}
	base := h.probeGo(ctx, module, p.base.environ)
	for _, step := range steps {
		e, probe := p.lint, base
		if step == "lint" && p.mode != "" {
			probe = h.probeGo(ctx, module, e.environ)
		}
		if step == "fmt" {
			e = p.base
		}
		probe = hostTools(probe, e.environ, module)
		if step == "lint" && name == SideReadthrough {
			probe.exe["golangci-lint"] = executableSHA("golangci-lint", e.environ, module)
		}
		in.Env[step], in.GoEnv[step], in.Executables[step] = e.environ, probe.env, probe.exe
		why = append(why, probe.why...)
		why = append(why, h.workspace(clone, module, probe.env["GOWORK"])...)
		for k, v := range probe.exe {
			if strings.HasPrefix(v, "unidentified: ") {
				why = append(why, k+" "+v)
			}
		}
	}
	if cfg != "" {
		var pw []string
		in.Plugins, pw = configPaths(clone, module, cfg)
		why = append(why, pw...)
	}
	in.Go = in.GoEnv["lint"]["GOVERSION"]
	slices.Sort(why)
	in.Unidentified = slices.Compact(why)
	if len(in.Unidentified) == 0 {
		in.Digest = h.digest(in)
	}
	p.in = h.shown(in)
	return p, nil
}

func (h *harness) shown(in Inputs) Inputs {
	out := in
	out.Env, out.GoEnv, out.Plugins = map[string][]string{}, map[string]map[string]string{}, nil
	for step, env := range in.Env {
		for _, kv := range env {
			k, v, _ := strings.Cut(kv, "=")
			out.Env[step] = append(out.Env[step], k+"="+h.showEnv(k, v))
		}
	}
	for step, env := range in.GoEnv {
		out.GoEnv[step] = map[string]string{}
		for k, v := range env {
			out.GoEnv[step][k] = h.showEnv(k, v)
		}
	}
	for k, v := range in.Plugins {
		if out.Plugins == nil {
			out.Plugins = map[string]string{}
		}
		out.Plugins[h.public(k)] = v
	}
	out.Unidentified = nil
	for _, s := range in.Unidentified {
		out.Unidentified = append(out.Unidentified, h.public(s))
	}
	return out
}

func (h *harness) digest(in Inputs) string {
	in.Digest = ""
	b, err := json.Marshal(in)
	if err != nil {
		return ""
	}
	return h.mac(b)
}

type goProbe struct {
	env map[string]string
	exe map[string]string
	why []string
}

func (h *harness) probeGo(ctx context.Context, dir string, environ []string) goProbe {
	p := goProbe{env: map[string]string{}, exe: map[string]string{}}
	bin, err := lookPath("go", environ, dir)
	if err != nil {
		p.why = append(p.why, err.Error())
		return p
	}
	p.exe["go"] = executableSHA(bin, nil, "")
	cmd := exec.CommandContext(ctx, bin, "env", "-json")
	cmd.Dir, cmd.Env = dir, environ
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		p.why = append(p.why, fmt.Sprintf("go env -json: %v: %s", err, strings.Join(strings.Fields(stderr.String()), " ")))
		return p
	}
	if err := json.Unmarshal(out, &p.env); err != nil {
		p.why = append(p.why, "go env -json: "+err.Error())
		return p
	}
	if root := p.env["GOROOT"]; filepath.IsAbs(root) {
		p.exe["GOROOT/bin/go"] = executableSHA(filepath.Join(root, "bin", "go"), nil, "")
		p.exe["GOROOT/go.env"] = optionalSHA(filepath.Join(root, "go.env"))
	} else {
		p.why = append(p.why, fmt.Sprintf("go env GOROOT is %q, not an absolute directory", root))
	}
	if tools := p.env["GOTOOLDIR"]; filepath.IsAbs(tools) {
		p.exe["compile"] = executableSHA(filepath.Join(tools, "compile"), nil, "")
	} else {
		p.why = append(p.why, fmt.Sprintf("go env GOTOOLDIR is %q, not an absolute directory", tools))
	}
	for _, k := range unrecordedGoEnv {
		delete(p.env, k)
	}
	return p
}

func hostTools(p goProbe, environ []string, dir string) goProbe {
	exe := maps.Clone(p.exe)
	cgo := p.env["CGO_ENABLED"] == "1"
	for _, t := range []struct {
		key, name string
		required  bool
	}{{"CC", command(p.env["CC"]), cgo}, {"CXX", command(p.env["CXX"]), false}, {"as", "as", false}, {"ld", "ld", false}, {"git", "git", false}} {
		if t.name == "" {
			exe[t.key] = "absent"
			continue
		}
		at, err := lookPath(t.name, environ, dir)
		switch {
		case errors.Is(err, errNotFound) && !t.required:
			exe[t.key] = "absent"
		case err != nil:
			exe[t.key] = "unidentified: " + err.Error()
		default:
			exe[t.key] = executableSHA(at, nil, "")
		}
	}
	p.exe = exe
	return p
}

func optionalSHA(path string) string {
	sum, err := fileSHA(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "absent"
	case err != nil:
		return "unidentified: " + err.Error()
	}
	return sum
}

func executableSHA(name string, environ []string, dir string) string {
	path := name
	if environ != nil {
		p, err := lookPath(name, environ, dir)
		if err != nil {
			return "unidentified: " + err.Error()
		}
		path = p
	}
	sum, err := fileSHA(path)
	if err != nil {
		return "unidentified: " + err.Error()
	}
	return sum
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

func resolve(path string) string {
	return resolveDepth(filepath.Clean(path), 40)
}

func resolveDepth(path string, depth int) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	if depth == 0 {
		return path
	}
	if t, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(t) {
			t = filepath.Join(filepath.Dir(path), t)
		}
		return resolveDepth(filepath.Clean(t), depth-1)
	}
	dir, base := filepath.Split(path)
	dir = filepath.Clean(dir)
	if dir == path {
		return path
	}
	return filepath.Join(resolveDepth(dir, depth-1), base)
}

func contained(tree, path, what string) []string {
	if r := resolve(path); !within(tree, r) {
		return []string{what + " resolves outside the pinned tree, to " + r}
	}
	return nil
}

func (h *harness) treeSymlinks(ctx context.Context, clone string) []string {
	out, err := h.output(ctx, clone, "git", "ls-files", "-s", "-z")
	if err != nil {
		return []string{"git ls-files of the clone: " + err.Error()}
	}
	var why []string
	for _, e := range strings.Split(out, "\x00") {
		meta, name, ok := strings.Cut(e, "\t")
		if ok && strings.HasPrefix(meta, "120000 ") {
			why = append(why, contained(clone, filepath.Join(clone, filepath.FromSlash(name)), "symlink "+name)...)
		}
	}
	return why
}

func replaces(rs []*modfile.Replace, base, tree, what string) []string {
	var why []string
	for _, r := range rs {
		if r.New.Version != "" {
			continue
		}
		p := r.New.Path
		if !filepath.IsAbs(p) {
			p = filepath.Join(base, p)
		}
		why = append(why, contained(tree, p, what+" replace "+r.Old.Path+" => "+r.New.Path)...)
	}
	return why
}

func modReplaces(tree, dir string) []string {
	gomod := filepath.Join(dir, "go.mod")
	b, err := os.ReadFile(gomod)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []string{"go.mod in " + dir + ": " + err.Error()}
	}
	f, err := modfile.Parse(gomod, b, nil)
	if err != nil {
		return []string{err.Error()}
	}
	return replaces(f.Replace, dir, tree, gomod)
}

func (h *harness) workspace(tree, module, gowork string) []string {
	why := modReplaces(tree, module)
	if gowork == "" || gowork == "off" {
		return why
	}
	if c := contained(tree, gowork, "GOWORK "+gowork); c != nil {
		return append(why, c...)
	}
	b, err := os.ReadFile(gowork)
	if err != nil {
		return append(why, "GOWORK "+gowork+": "+err.Error())
	}
	w, err := modfile.ParseWork(gowork, b, nil)
	if err != nil {
		return append(why, err.Error())
	}
	base := filepath.Dir(gowork)
	why = append(why, replaces(w.Replace, base, tree, gowork)...)
	for _, u := range w.Use {
		p := u.Path
		if !filepath.IsAbs(p) {
			p = filepath.Join(base, p)
		}
		if c := contained(tree, p, gowork+" use "+u.Path); c != nil {
			why = append(why, c...)
			continue
		}
		why = append(why, modReplaces(tree, p)...)
	}
	return why
}

type runPaths struct {
	RelativePathMode string `yaml:"relative-path-mode"`
}

func basePath(mode, cfgDir, module, tree string) (string, error) {
	switch mode {
	case "", "cfg":
		return cfgDir, nil
	case "wd":
		return module, nil
	case "gitroot":
		return tree, nil
	case "gomod":
		for d := module; ; d = filepath.Dir(d) {
			if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
				return d, nil
			}
			if filepath.Dir(d) == d {
				return filepath.Dir(os.DevNull), nil
			}
		}
	}
	return "", fmt.Errorf("run.relative-path-mode %q is not one golangci-lint knows", mode)
}

var placeholder = regexp.MustCompile(`\$\{[^}]*\}`)

type linterPaths struct {
	Custom map[string]struct {
		Path string `yaml:"path"`
	} `yaml:"custom"`
	Goheader struct {
		TemplatePath string `yaml:"template-path"`
	} `yaml:"goheader"`
	Gocritic struct {
		Settings map[string]map[string]any `yaml:"settings"`
	} `yaml:"gocritic"`
}

func (c linterPaths) ruleguard() []string {
	var out []string
	for checker, params := range c.Gocritic.Settings {
		if !strings.EqualFold(checker, "ruleguard") {
			continue
		}
		for k, v := range params {
			if r, ok := v.(string); ok && strings.EqualFold(k, "rules") && r != "" {
				out = append(out, r)
			}
		}
	}
	slices.Sort(out)
	return out
}

type pathContext struct {
	mode, cfgDir, module, tree string
}

func (pc pathContext) expand(raw, what string) (string, []string) {
	t := raw
	if strings.Contains(t, "${base-path}") {
		base, err := basePath(pc.mode, pc.cfgDir, pc.module, pc.tree)
		if err != nil {
			return "", []string{what + " " + raw + ": " + err.Error()}
		}
		t = strings.ReplaceAll(t, "${base-path}", base)
	}
	t = strings.ReplaceAll(t, "${config-path}", pc.cfgDir)
	if p := placeholder.FindString(t); p != "" {
		return "", []string{what + " " + raw + " holds " + p + ", which the harness cannot resolve"}
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(pc.module, t)
	}
	return t, nil
}

func (pc pathContext) rulesFiles(raw string) []string {
	what := "gocritic ruleguard rules"
	var why []string
	for _, pattern := range strings.Split(raw, ",") {
		pattern = strings.TrimSpace(pattern)
		t, bad := pc.expand(pattern, what)
		if bad != nil {
			why = append(why, bad...)
			continue
		}
		if c := contained(pc.tree, t, what+" "+pattern); c != nil {
			why = append(why, c...)
			continue
		}
		matches, err := filepath.Glob(t)
		if err != nil {
			why = append(why, what+" "+pattern+": "+err.Error())
			continue
		}
		for _, m := range matches {
			why = append(why, contained(pc.tree, m, what+" "+pattern+" match "+filepath.Base(m))...)
		}
	}
	return why
}

func configPaths(tree, module, cfg string) (map[string]string, []string) {
	b, err := os.ReadFile(cfg)
	if err != nil {
		return nil, []string{"config " + filepath.Base(cfg) + ": " + err.Error()}
	}
	if filepath.Ext(cfg) == ".toml" {
		if bytes.Contains(b, []byte("custom")) || bytes.Contains(b, []byte("template-path")) || bytes.Contains(bytes.ToLower(b), []byte("ruleguard")) {
			return nil, []string{"config " + filepath.Base(cfg) + " may name plugin, template or rules files, which TOML is not read for"}
		}
		return nil, nil
	}
	var doc struct {
		Run     runPaths `yaml:"run"`
		Linters struct {
			Settings linterPaths `yaml:"settings"`
		} `yaml:"linters"`
		LintersSettings linterPaths `yaml:"linters-settings"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, []string{"config " + filepath.Base(cfg) + ": " + err.Error()}
	}
	cfgDir := filepath.Dir(cfg)
	pc := pathContext{mode: doc.Run.RelativePathMode, cfgDir: cfgDir, module: module, tree: tree}
	var out map[string]string
	var why []string
	for _, c := range []linterPaths{doc.Linters.Settings, doc.LintersSettings} {
		for _, l := range c.Custom {
			if l.Path == "" {
				continue
			}
			bases := []string{cfgDir, module, tree}
			if filepath.IsAbs(l.Path) {
				bases = []string{""}
			}
			var bad []string
			for _, base := range bases {
				bad = append(bad, contained(tree, filepath.Join(base, l.Path), "plugin "+l.Path)...)
			}
			if bad != nil {
				why = append(why, bad[0])
				continue
			}
			sum, err := fileSHA(filepath.Join(bases[0], l.Path))
			if err != nil {
				why = append(why, "plugin "+l.Path+" cannot be read: "+err.Error())
				continue
			}
			if out == nil {
				out = map[string]string{}
			}
			out[l.Path] = sum
		}
		if raw := c.Goheader.TemplatePath; raw != "" {
			t, bad := pc.expand(raw, "goheader template-path")
			if bad == nil {
				bad = contained(tree, t, "goheader template-path "+raw)
			}
			why = append(why, bad...)
		}
		for _, raw := range c.ruleguard() {
			why = append(why, pc.rulesFiles(raw)...)
		}
	}
	return out, why
}

func (h *harness) outsideCommit(ctx context.Context, clone string) []string {
	st, err := h.output(ctx, clone, "git", "status", "--porcelain", "--ignored", "--untracked-files=all")
	if err != nil {
		return []string{"git status of the clone: " + err.Error()}
	}
	if st == "" {
		return nil
	}
	lines := strings.Split(st, "\n")
	more := ""
	if len(lines) > 3 {
		lines, more = lines[:3], fmt.Sprintf(" and %d more", len(lines)-3)
	}
	return []string{"the clone holds files outside its commit: " + strings.Join(lines, ", ") + more}
}

func withModulesMode(flags, mode string) string {
	return strings.TrimSpace(flags + " -mod=" + mode)
}

var errNotFound = errors.New("not found on the step PATH")

func lookPath(name string, environ []string, dir string) (string, error) {
	if strings.ContainsRune(name, filepath.Separator) {
		return name, nil
	}
	path := ""
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			d = "."
		}
		p := filepath.Join(d, name)
		at := p
		if !filepath.IsAbs(p) {
			at = filepath.Join(dir, p)
		}
		if st, err := os.Stat(at); err != nil || !st.Mode().IsRegular() || syscall.Access(at, 1) != nil {
			continue
		}
		if !filepath.IsAbs(p) {
			return "", fmt.Errorf("%s: the step PATH finds it relative to the working directory, as %s", name, p)
		}
		return p, nil
	}
	return "", fmt.Errorf("%s: %w", name, errNotFound)
}
