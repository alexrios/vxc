package optionparity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/tools/txtar"
)

func defaultsFiles(files []txtar.File) ([]txtar.File, error) {
	fs := slices.Clone(files)
	i := slices.IndexFunc(fs, func(f txtar.File) bool { return f.Name == ".golangci.yml" })
	block := []byte("\n" + uncappedIssues)
	if i < 0 || !bytes.Contains(fs[i].Data, block) || bytes.Count(fs[i].Data, []byte("\nissues:\n")) != 1 {
		return nil, fmt.Errorf("expected one injected issues block in .golangci.yml")
	}
	fs[i].Data = bytes.Replace(fs[i].Data, block, []byte("\n"), 1)
	return fs, nil
}

var errUnstableDefaults = errors.New("golangci-lint's output is not deterministic across three cold runs with default issue limits")

func (r *Recorder) defaults(ctx context.Context, l Linter, files []txtar.File) (Result, error) {
	fs, err := defaultsFiles(files)
	if err != nil {
		return Result{}, err
	}
	var runs [3]Result
	for i := range runs {
		runs[i], err = Golangci(ctx, r.Env, fs, l.Section == "formatters")
		if err != nil {
			return Result{}, err
		}
	}
	return defaultsResult(l, files, runs)
}

func defaultsResult(l Linter, files []txtar.File, runs [3]Result) (Result, error) {
	previous, _, err := decode(DefaultsFile, files)
	if err != nil {
		return Result{}, err
	}
	first := runs[0]
	if Same(first, runs[1]) && Same(first, runs[2]) && !strings.HasPrefix(previous.Stdout, outcomeMarker) {
		return first, exact(first)
	}
	if l.Section != "linters" || first.Exit != 1 {
		return Result{}, errUnstableDefaults
	}
	issues, err := defaultCandidates(files, l.Name)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errUnstableDefaults, err)
	}
	for i, run := range runs {
		run.Stdout, err = defaultOutcome(issues, l.Name, run.Stdout)
		if err != nil {
			return Result{}, fmt.Errorf("%w: run %d: %w", errUnstableDefaults, i+1, err)
		}
		if i == 0 {
			first = run
		} else if !Same(first, run) {
			return Result{}, errUnstableDefaults
		}
	}
	return first, exact(first)
}

func (r *Recorder) recordDefaults(ctx context.Context, inv Inventory, only []string) ([]Uncovered, error) {
	var mu sync.Mutex
	var miss []Uncovered
	err := r.rewrite(inv, only, func(l Linter, path string) ([]byte, error) {
		a, err := txtar.ParseFile(path)
		if err != nil {
			return nil, err
		}
		now := r.Now
		if now == nil {
			now = zeroTime
		}
		start := now()
		got, err := r.defaults(ctx, l, a.Files)
		name := strings.TrimSuffix(filepath.Base(path), ".txtar")
		elapsed := now().Sub(start)
		mu.Lock()
		fmt.Fprintf(r.Log, "%s/%s @defaults %s\n", l.Name, name, elapsed)
		if errors.Is(err, errUnstableDefaults) {
			u := Uncovered{Linter: l.Name, Point: DefaultsFile + "/" + name, Reason: err.Error()}
			miss = append(miss, u)
			fmt.Fprintf(r.Log, "  uncovered %s %s: %s\n", l.Name, u.Point, u.Reason)
			mu.Unlock()
			return nil, nil
		}
		mu.Unlock()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		want, found, err := decode(DefaultsFile, a.Files)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if found {
			if !Same(want, got) {
				return nil, fmt.Errorf("%s: golangci-lint now prints other output for %s", path, DefaultsFile)
			}
			return nil, nil
		}
		a.Files = append(a.Files, encode(DefaultsFile, got)...)
		return txtar.Format(a), nil
	})
	slices.SortFunc(miss, func(a, b Uncovered) int {
		return strings.Compare(a.Linter+"/"+a.Point, b.Linter+"/"+b.Point)
	})
	return miss, err
}

func zeroTime() time.Time { return time.Time{} }
