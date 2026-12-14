// Package lines runs the long-line shortener of golines (golangci/golines v0.16.0, MIT, see NOTICE) with the settings
// golangci-lint 2.15.0 passes it, so vxfmt formats as golangci-lint fmt does.
package lines

import (
	"bytes"
	"go/format"

	"github.com/versatile-sh/vxc/fmt/internal/golines/shorten"
)

// Config holds golines' settings, passed to golines as golangci-lint passes them.
type Config struct {
	MaxLen         int
	TabLen         int
	ChainSplitDots bool
	ReformatTags   bool
	ShortenComment bool
}

// Default is golines' default configuration.
func Default() Config {
	return Config{MaxLen: 100, TabLen: 4, ChainSplitDots: true, ReformatTags: true}
}

func (c Config) shortener() *shorten.Shortener {
	return shorten.NewShortener(&shorten.Config{MaxLen: c.MaxLen, TabLen: c.TabLen, ShortenComments: c.ShortenComment, ReformatTags: c.ReformatTags, ChainSplitDots: c.ChainSplitDots})
}

// Process shortens the long lines of src as golines does and returns its output. A gofmt-clean src that golines
// leaves untouched is returned after one go/format pass instead of golines' two, with the same bytes.
func Process(src []byte, cfg Config) ([]byte, error) {
	s := cfg.shortener()
	if s.Untouched(src) {
		if out, err := format.Source(src); err == nil && bytes.Equal(out, src) {
			return src, nil
		}
	}
	return s.Process(src)
}

// Upstream runs golines' own Process, without the clean-file shortcut of Process.
func Upstream(src []byte, cfg Config) ([]byte, error) {
	return cfg.shortener().Process(src)
}

// Untouched reports whether golines leaves src, which gofmt leaves unchanged, as it is.
func Untouched(src []byte, cfg Config) bool {
	return cfg.shortener().Untouched(src)
}
