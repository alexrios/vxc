//go:build !linux

package mutate

import "errors"

type tracker struct{}

func newTracker(string) (*tracker, error) {
	return nil, errors.New("no change tracking on this platform")
}

func (t *tracker) close() {}

func (t *tracker) watchTree(string) error { return nil }

func (t *tracker) forget(string) {}

func (t *tracker) drain() (map[string]bool, bool) { return nil, true }
