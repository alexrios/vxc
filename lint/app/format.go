package app

import (
	"errors"
	"io"
	"slices"
	"sync"

	"github.com/versatile-sh/vxc/kit/port"
	"github.com/versatile-sh/vxc/lint/migrate"
	"github.com/versatile-sh/vxc/lint/rules"
)

var nativeFormatters = migrate.Formatters

// Formatter reports the files the formatter name would change under root, as golangci-lint does, with the
// config at config and the linters.exclusions.generated mode.
type Formatter func(root, config, name, generated string) ([]port.Finding, error)

// FormatterMany reports the files each formatter in names would change under root in names order, sharing one walk,
// with the config at config and the linters.exclusions.generated mode.
type FormatterMany func(root, config string, names []string, generated string) ([]port.Finding, error)

// FormatFixer applies configured golangci-lint formatters under root, returning changed files and any unified diff.
type FormatFixer func(root, config string, names []string, generated string, diffOnly bool) (changed []string, diff []byte, err error)

// FormatFilesFixer applies configured formatters only to the specified files under root, returning changed files
// and any unified diff when diffOnly is true.
type FormatFilesFixer func(root, config string, names, files []string, generated string, diffOnly bool) (changed []string, diff []byte, err error)

// Reproduced returns the formatters of the golangci-lint config at config that a Formatter reports exactly as golangci-lint
// does when run from root; the others stay delegated.
type Reproduced func(root, config string) []string

func (t Tool) reproduced() Reproduced {
	switch {
	case t.Format == nil && t.FormatMany == nil:
		return nil
	case t.Reproduced != nil:
		return t.Reproduced
	}
	return func(string, string) []string { return nativeFormatters }
}

func splitFormatters(names, native []string) (rest, formatters []string) {
	for _, n := range names {
		if slices.Contains(nativeFormatters, n) && !slices.Contains(native, n) {
			return names, nil
		}
	}
	for _, n := range names {
		if slices.Contains(native, n) {
			formatters = append(formatters, n)
		} else {
			rest = append(rest, n)
		}
	}
	return rest, formatters
}

func startFormat(f Formatter, many FormatterMany, d *delegation, root string) func() ([]port.Finding, error) {
	if (f == nil && many == nil) || d == nil || len(d.formatters) == 0 {
		return func() ([]port.Finding, error) { return nil, nil }
	}
	done := make(chan delegated, 1)
	go func() {
		if many != nil && (len(d.formatters) > 1 || f == nil) {
			found, err := many(root, d.config, d.formatters, d.generated)
			done <- delegated{found: found, err: err}
			return
		}
		if len(d.formatters) == 1 {
			found, err := f(root, d.config, d.formatters[0], d.generated)
			done <- delegated{found: found, err: err}
			return
		}
		results := make([]delegated, len(d.formatters))
		var wg sync.WaitGroup
		for i, n := range d.formatters {
			wg.Go(func() {
				found, err := f(root, d.config, n, d.generated)
				results[i] = delegated{found: found, err: err}
			})
		}
		wg.Wait()
		var out delegated
		for _, r := range results {
			if r.err != nil {
				out.err = r.err
				break
			}
			out.found = append(out.found, r.found...)
		}
		done <- out
	}()
	return func() ([]port.Finding, error) {
		r := <-done
		return r.found, r.err
	}
}

func formatterNames(d *delegation) []string {
	if d == nil {
		return nil
	}
	return d.formatters
}

func filterFormatted(wait func() ([]port.Finding, error), cfg *rules.Config, root string, names []string, ignoreNolint bool, led *ledger, errOut io.Writer) ([]port.Finding, error) {
	found, err := wait()
	if se, ok := errors.AsType[interface {
		error
		ExitStatus() int
	}](err); ok {
		return nil, configError{err: se, code: se.ExitStatus()}
	}
	if err != nil {
		return nil, err
	}
	return filterTyped(cfg, root, found, names, ignoreNolint, led, errOut), nil
}
