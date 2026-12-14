package main

import "testing"

func TestGoMutestingWithAnExecScriptListsInsteadOfRunningTheNativePass(t *testing.T) {
	if !execVerdicts("go-mutesting", map[string][]string{"exec": {"./check.sh"}}) {
		t.Fatal("an exec script decides every verdict, so the native pass is not needed")
	}
	if execVerdicts("go-mutesting", map[string][]string{}) || execVerdicts("gremlins", map[string][]string{"exec": {"x"}}) {
		t.Fatal("without an exec script, or for another peer, the native pass decides the verdicts")
	}
}
