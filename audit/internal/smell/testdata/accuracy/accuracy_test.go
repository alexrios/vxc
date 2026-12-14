package accuracy

import (
	"sync"
	"testing"

	"example.com/assert"
	"example.com/is"
	"example.com/other"
	"golang.org/x/sync/errgroup"
)

func TestMustLocal(t *testing.T) {
	MustInt("42")
	Checksum("abc")
}

func TestFixtureAndLog(t *testing.T) {
	b := newBox(t)
	b.Set(1)
	logBox(t, b)
}

func TestHelperAsserts(t *testing.T) {
	checkEq(t, len("a"), 1)
}

func TestTransitive(t *testing.T) {
	viaWrapper(t, 1)
}

func TestRunHelper(t *testing.T) {
	viaRun(t)
}

func TestCycle(t *testing.T) {
	pingA(t)
}

func TestExternalCallee(t *testing.T) {
	other.Verify(t, 1)
}

func TestBoundExternal(t *testing.T) {
	is := is.New(t)
	is.Equal(len("a"), 1)
}

func TestBoundLocal(t *testing.T) {
	is := newIs(t)
	is.Equal(len("a"), 1)
}

func TestSelectorPrefix(t *testing.T) {
	assert.Equal(t, len("a"), 1)
}

func TestWaitGroupGo(t *testing.T) {
	var wg sync.WaitGroup
	wg.Go(func() {
		t.Fatalf("boom")
	})
	wg.Wait()
}

func TestErrgroupGo(t *testing.T) {
	var g errgroup.Group
	g.Go(func() error {
		t.FailNow()
		return nil
	})
	_ = g.Wait()
}

func TestGoErrorIsFine(t *testing.T) {
	var wg sync.WaitGroup
	wg.Go(func() {
		t.Error("ok")
	})
	wg.Wait()
}
