package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/versatile-sh/vxc/audit/internal/migrate"
)

func runMigrate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(migrate.Tool+" migrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.String("from", "auto", "peer to migrate from: gremlins, go-mutesting, gorgon or auto")
	dryRun := fs.Bool("dry-run", false, "print the mapping, the config and the CI diff without writing any file")
	cfg := fs.String("o", "", "config file to write, YAML unless the name ends in .json (default: .vxaudit.yaml in the repository root)")
	ci := fs.Bool("ci", false, "rewrite the CI lines that call the peer, printing a diff")
	asJSON := fs.Bool("json", false, "print the result as JSON, with a gaps section")
	home := fs.String("home", defaultHome(), "directory searched for the peer's user-level config")
	if err := fs.Parse(args); err != nil {
		return parseExit(err)
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "%s migrate: give at most one repository directory\n", migrate.Tool)
		return 2
	}
	root := "."
	if fs.NArg() == 1 {
		root = fs.Arg(0)
	}
	res, err := migrate.Run(migrate.Options{Root: root, From: *from, Config: *cfg, DryRun: *dryRun, CI: *ci, Home: *home})
	if err != nil {
		return fail(stderr, err)
	}
	if *asJSON {
		err = migrate.WriteJSON(stdout, res)
	} else {
		err = migrate.WriteText(stdout, res, *dryRun)
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

func defaultHome() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
