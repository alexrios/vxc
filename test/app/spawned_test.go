package app

import (
	"slices"
	"testing"

	"github.com/versatile-sh/vxc/test/resultcache"
	"github.com/versatile-sh/vxc/test/spawntrace"
)

func TestTracedInputsKeepReadsUnderTheRootAndTheToolEnvironmentOnly(t *testing.T) {
	store := resultcache.Results{Root: "/repo", Ignore: resultcache.DefaultIgnore}
	got, wrote := tracedInputs(store, []resultcache.Input{{Op: "open", Name: "a.txt"}}, spawntrace.Trace{Reads: []spawntrace.Read{
		{Op: "open", Path: "/real/repo/s/ok.sh"},
		{Op: "stat", Path: "/repo/x"},
		{Op: "open", Path: "/repo/a.txt"},
		{Op: "open", Path: "/repository/other"},
		{Op: "open", Path: "/usr/bin/sh"},
		{Op: spawntrace.OpWrite, Path: "/real/repo/out.txt"},
	}}, []string{"/repo", "/real/repo"}, []string{"GOFLAGS=-v", "GOCACHE=/c", "HOME=/h", "LC_ALL=C", "EDITOR=vi"})
	want := []resultcache.Input{
		{Op: "getenv", Name: "GOFLAGS"}, {Op: "getenv", Name: "LC_ALL"},
		{Op: "open", Name: "a.txt"}, {Op: "read", Name: "a.txt"}, {Op: "read", Name: "s/ok.sh"}, {Op: "statbody", Name: "x"},
	}
	if !slices.Equal(got, want) || !slices.Equal(wrote, []string{"out.txt"}) {
		t.Fatalf("got %v, wrote %v, want %v", got, wrote, want)
	}
}

func TestTracedInputsKeyDescendantReadsOfModuleFilesByMeaning(t *testing.T) {
	store := resultcache.Results{Root: "/repo", Ignore: resultcache.DefaultIgnore}
	got, _ := tracedInputs(store, []resultcache.Input{{Op: "open", Name: "go.mod"}}, spawntrace.Trace{Reads: []spawntrace.Read{
		{Op: "open", Path: "/repo/go.mod"}, {Op: "stat", Path: "/repo/go.mod"}, {Op: "open", Path: "/repo/go.sum"}, {Op: "open", Path: "/repo/sub/go.mod"},
	}}, []string{"/repo"}, nil)
	want := []resultcache.Input{
		{Op: "open", Name: "go.mod"}, {Op: "openmod", Name: "go.mod"}, {Op: "openmod", Name: "sub/go.mod"},
		{Op: "opensum", Name: "go.sum"}, {Op: "statkind", Name: "go.mod"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
