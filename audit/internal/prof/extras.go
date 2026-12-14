package prof

import "fmt"

type labeledExtra struct {
	Name    string
	Enabled func(o Options) bool
	Helper  func(pkgName string) []byte
	Args    func(o Options, dir string, run int) []string
	Own     bool
	Bind    func(o Options) labeledExtra
	Env     []string
	Collect func(c *labeledCollect) error
}

type labeledCollect struct {
	Options Options
	Run     int
	Dir     string
	Output  string
	Tests   map[string]*TestProfile
}

var labeledExtras = []labeledExtra{blockExtra, allocExtra, allocExactExtra, allocStableExtra}

func activeExtras(o Options) []labeledExtra {
	var out []labeledExtra
	for _, x := range labeledExtras {
		if x.Enabled(o) {
			if x.Bind != nil {
				x = x.Bind(o)
			}
			out = append(out, x)
		}
	}
	return out
}

func extraArgs(extras []labeledExtra, o Options, dir string, run int) []string {
	var out []string
	for _, x := range extras {
		if x.Args != nil {
			out = append(out, x.Args(o, dir, run)...)
		}
	}
	return out
}

func collectExtras(extras []labeledExtra, c *labeledCollect) error {
	for _, x := range extras {
		if x.Collect == nil {
			continue
		}
		if err := x.Collect(c); err != nil {
			return fmt.Errorf("%s: %w", x.Name, err)
		}
	}
	return nil
}

func extrasEnv(extras []labeledExtra) []string {
	var out []string
	for _, x := range extras {
		out = append(out, x.Env...)
	}
	return out
}
