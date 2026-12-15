//go:build !darwin && !linux

package dirwatch

type backend struct{}

func newWatcher(_ watchTargets, _ Options) (*Watcher, error) {
	return nil, ErrUnsupported
}

func (*backend) pollDirtyLocked() bool { return true }
func (*backend) closeLocked() error    { return nil }
func (*backend) fdCountLocked() int    { return 0 }
