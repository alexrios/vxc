package checker_test

import (
	"flag"
)

func flagsWithEmptyName() {
	/*! empty flag name */
	_ = flag.Bool("", false, "") //@ diag(`flagName: empty flag name`) diag("commentFormatting: put a space between `//` and comment text")
}

func flagsWithHyphenPrefix() {
	/*! flag name "-name" should not start with a hyphen */
	_ = flag.Bool("-name", false, "") //@ diag(`flagName: flag name "-name" should not start with a hyphen`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "--name" should not start with a hyphen */
	_ = flag.Bool("--name", false, "") //@ diag(`flagName: flag name "--name" should not start with a hyphen`) diag("commentFormatting: put a space between `//` and comment text")
}

func flagsWithEqSign() {
	/*! flag name "foo=bar" should not contain '=' */
	_ = flag.Bool("foo=bar", false, "") //@ diag(`flagName: flag name "foo=bar" should not contain '='`) diag("commentFormatting: put a space between `//` and comment text")

	const flagName = "foo="

	/*! flag name "foo=" should not contain '=' */
	_ = flag.Bool(flagName, false, "") //@ diag(`flagName: flag name "foo=" should not contain '='`) diag("commentFormatting: put a space between `//` and comment text")
}

func flagsWithWhitespace() {
	/*! flag name " name" contains whitespace */
	_ = flag.Bool(" name", false, "") //@ diag(`flagName: flag name " name" contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "  name  " contains whitespace */
	_ = flag.Duration("  name  ", 0, "") //@ diag(`flagName: flag name "  name  " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "  name " contains whitespace */
	_ = flag.Float64("  name ", 0, "") //@ diag(`flagName: flag name "  name " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name " contains whitespace */
	_ = flag.String("name ", "", "") //@ diag(`flagName: flag name "name " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name      " contains whitespace */
	_ = flag.Int("name      ", 0, "") //@ diag(`flagName: flag name "name      " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name    " contains whitespace */
	_ = flag.Int64("name    ", 0, "") //@ diag(`flagName: flag name "name    " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name  " contains whitespace */
	_ = flag.Uint("name  ", 0, "") //@ diag(`flagName: flag name "name  " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "   name   " contains whitespace */
	_ = flag.Uint64("   name   ", 0, "") //@ diag(`flagName: flag name "   name   " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")

	/*! flag name " name" contains whitespace */
	flag.BoolVar(nil, " name", false, "") //@ diag(`flagName: flag name " name" contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "  name  " contains whitespace */
	flag.DurationVar(nil, "  name  ", 0, "") //@ diag(`flagName: flag name "  name  " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "  name " contains whitespace */
	flag.Float64Var(nil, "  name ", 0, "") //@ diag(`flagName: flag name "  name " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name " contains whitespace */
	flag.StringVar(nil, "name ", "", "") //@ diag(`flagName: flag name "name " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name      " contains whitespace */
	flag.IntVar(nil, "name      ", 0, "") //@ diag(`flagName: flag name "name      " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name    " contains whitespace */
	flag.Int64Var(nil, "name    ", 0, "") //@ diag(`flagName: flag name "name    " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "name  " contains whitespace */
	flag.UintVar(nil, "name  ", 0, "") //@ diag(`flagName: flag name "name  " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
	/*! flag name "   name   " contains whitespace */
	flag.Uint64Var(nil, "   name   ", 0, "") //@ diag(`flagName: flag name "   name   " contains whitespace`) diag("commentFormatting: put a space between `//` and comment text")
}
