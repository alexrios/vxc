package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"
)

const (
	stdVetFormat = "vxtest std vet facts 1"
	stdVetFile   = "vetfacts.json"
)

type stdFact struct {
	File string
	Size int64
	Sum  string
}

type stdFacts struct {
	Key   string
	Facts map[string]stdFact
}

func (s *schedBatch) stdVetKey(v *vetter) string {
	m := s.std
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%q\x00%s\x00%s\x00", stdVetFormat, v.id, v.tool, factFlags, v.goVersion, filepath.Base(m.dir))
	sums, newest, errs := make([]string, len(m.ids)), make([]time.Time, len(m.ids)), make([]error, len(m.ids))
	each(len(m.ids), func(i int) {
		l, ok := v.deps[m.ids[i]]
		if !ok {
			errs[i] = fs.ErrNotExist
			return
		}
		one := sha256.New()
		fmt.Fprintf(one, "%q\x00", v.vetImports(l))
		for _, f := range abs(l.Dir, slices.Concat(l.IgnoredGoFiles, l.IgnoredOtherFiles)) {
			mod, err := statLine(one, f)
			if err != nil {
				errs[i] = err
				return
			}
			if mod.After(newest[i]) {
				newest[i] = mod
			}
		}
		sums[i] = hex.EncodeToString(one.Sum(nil))
	})
	if errors.Join(errs...) != nil || s.c.objs.now().Sub(slices.MaxFunc(newest, time.Time.Compare)) < racyFor {
		return ""
	}
	for i, id := range m.ids {
		fmt.Fprintf(h, "%s %s %s\x00", id, m.found[id].Sum, sums[i])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *schedBatch) recallStdVet(v *vetter) {
	if s == nil || s.std == nil || !s.std.exported || s.std.found == nil || !v.wantsFacts() {
		return
	}
	key := s.stdVetKey(v)
	if key == "" {
		return
	}
	s.std.vetKey = key
	raw, err := readFile(filepath.Join(s.std.dir, stdVetFile))
	if err != nil {
		return
	}
	var got stdFacts
	if json.Unmarshal(raw, &got) != nil || got.Key != key {
		return
	}
	now := s.c.objs.now()
	var lost atomic.Bool
	each(len(s.std.ids), func(i int) {
		if f, ok := got.Facts[s.std.ids[i]]; ok && !alive(filepath.Join(v.cfg.Dir, f.File), f.Size, now) {
			lost.Store(true)
		}
	})
	if lost.Load() {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, id := range s.std.ids {
		if f, ok := got.Facts[id]; ok {
			r := factResult{vetx: vetx{file: filepath.Join(v.cfg.Dir, f.File), sum: f.Sum}}
			v.facts[id] = func() factResult { return r }
		}
	}
}

func (s *schedBatch) saveStdVet(v *vetter) {
	if s == nil || s.std == nil || s.std.vetKey == "" || v == nil {
		return
	}
	v.mu.Lock()
	fresh := maps.Clone(v.computed)
	v.mu.Unlock()
	out := stdFacts{Key: s.std.vetKey, Facts: map[string]stdFact{}}
	grew := false
	for _, id := range s.std.ids {
		got, ok := fresh[id]
		if !ok {
			continue
		}
		info, err := os.Stat(got.file)
		if err != nil || filepath.Dir(got.file) != filepath.Clean(v.cfg.Dir) {
			continue
		}
		grew = true
		out.Facts[id] = stdFact{filepath.Base(got.file), info.Size(), got.sum}
	}
	if !grew || s.stdVetKey(v) != s.std.vetKey {
		return
	}
	file := filepath.Join(s.std.dir, stdVetFile)
	if raw, err := readFile(file); err == nil {
		var old stdFacts
		if json.Unmarshal(raw, &old) == nil && old.Key == out.Key {
			for id, f := range old.Facts {
				if _, ok := out.Facts[id]; !ok {
					out.Facts[id] = f
				}
			}
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return
	}
	_ = publish(s.std.dir, file, raw)
}
