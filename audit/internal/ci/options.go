package ci

import (
	"github.com/versatile-sh/vxc/audit/internal/hostenv"
	"io"
	"time"
)

// Options configure one CI pass over the module in Dir.
type Options struct {
	Dir      string
	Base     string
	Patterns []string
	CacheDir string
	Jobs     int
	Retries  int
	Full     bool
	NoVet    bool
	GoTest   bool
	NoFast   bool
	Force    bool
	Linter   string
	Shard    ShardSpec

	VxtestCache string
	VxtestBin   string
	Env         []string
	Host        hostenv.Env
	Backend     Backend
	Log         io.Writer
	Now         func() time.Time
}

func (o Options) logf(format string, args ...any) {
	if o.Log != nil {
		_, _ = io.WriteString(o.Log, sprintf(format, args...)+"\n")
	}
}

func (o Options) environ() []string {
	if len(o.Env) == 0 {
		return nil
	}
	return o.Env
}
