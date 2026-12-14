// Command vxaudit finds bad Go tests: smells in their code and, with -mutate, tests that cannot catch a fault.
package main

import (
	"io"
	"os"
	"strings"

	"github.com/versatile-sh/vxc/audit/internal/attest"
	"github.com/versatile-sh/vxc/audit/internal/mcp"
)

type subcommand func(args []string, stdout, stderr io.Writer) int

var subcommands = map[string]subcommand{
	"analyze":      runAnalyze,
	"apply":        runApply,
	"merge":        runMerge,
	"mcp":          func(_ []string, stdout, stderr io.Writer) int { return mcp.Main(nil, stdout, stderr) },
	"attest":       attest.Main,
	"select":       runSelect,
	"ci":           runCI,
	"ci-comment":   runCIComment,
	"replay":       runReplay,
	"compare":      runCompare,
	"tui":          runTUI,
	"insights":     runInsights,
	"budget":       runBudget,
	"quarantine":   runQuarantine,
	"gen":          runGen,
	"verify-test":  runVerifyTest,
	"migrate":      runMigrate,
	"config":       runConfig,
	"gremlins":     runGremlins,
	"gorgon":       runGorgon,
	"go-mutesting": runMutesting,
	"verify": func(args []string, stdout, stderr io.Writer) int {
		return attest.Main(append([]string{"verify"}, args...), stdout, stderr)
	},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if sub, ok := subcommands[args[0]]; ok {
			return sub(args[1:], stdout, stderr)
		}
	}
	return runAnalyze(args, stdout, stderr)
}
