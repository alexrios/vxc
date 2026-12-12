package app

import (
	"context"
	"os/exec"
	"sync"
)

type groupsKey struct{}

var groupReports sync.Map

// WithProcessGroups returns a context that makes Test start each test binary in its own process group, where the platform has one, and call report with that group's id once the binary has started.
func WithProcessGroups(ctx context.Context, report func(pgid int)) context.Context {
	return context.WithValue(ctx, groupsKey{}, report)
}

func grouped(ctx context.Context, cmd *exec.Cmd) {
	report, _ := ctx.Value(groupsKey{}).(func(int))
	if report != nil && ownGroup(cmd) {
		groupReports.Store(cmd, report)
	}
}

func forget(cmd *exec.Cmd) { groupReports.Delete(cmd) }

func started(cmd *exec.Cmd) {
	if report, ok := groupReports.LoadAndDelete(cmd); ok && cmd.Process != nil {
		report.(func(int))(cmd.Process.Pid)
	}
}
