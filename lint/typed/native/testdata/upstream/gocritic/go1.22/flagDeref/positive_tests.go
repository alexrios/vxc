package checker_test

import "flag"

var (
	/*! immediate deref in *flag.Bool("global1", false, "") is most likely an error; consider using flag.BoolVar */
	_ = *flag.Bool("global1", false, "") //@ diag(`flagDeref: immediate deref in *flag.Bool("global1", false, "") is most likely an error; consider using flag.BoolVar`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Float64("global2", 0, "") is most likely an error; consider using flag.Float64Var */
	_ = *flag.Float64("global2", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Float64("global2", 0, "") is most likely an error; consider using flag.Float64Var`) diag("commentFormatting: put a space between `//` and comment text")
)

func shouldWarn() {
	/*! immediate deref in *flag.Bool("b", false, "") is most likely an error; consider using flag.BoolVar */
	_ = *flag.Bool("b", false, "") //@ diag(`flagDeref: immediate deref in *flag.Bool("b", false, "") is most likely an error; consider using flag.BoolVar`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Duration("d", 0, "") is most likely an error; consider using flag.DurationVar */
	_ = *flag.Duration("d", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Duration("d", 0, "") is most likely an error; consider using flag.DurationVar`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Float64("f64", 0, "") is most likely an error; consider using flag.Float64Var */
	_ = *flag.Float64("f64", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Float64("f64", 0, "") is most likely an error; consider using flag.Float64Var`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Int("i", 0, "") is most likely an error; consider using flag.IntVar */
	_ = *flag.Int("i", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Int("i", 0, "") is most likely an error; consider using flag.IntVar`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Int64("i64", 0, "") is most likely an error; consider using flag.Int64Var */
	_ = *flag.Int64("i64", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Int64("i64", 0, "") is most likely an error; consider using flag.Int64Var`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.String("s", "", "") is most likely an error; consider using flag.StringVar */
	_ = *flag.String("s", "", "") //@ diag(`flagDeref: immediate deref in *flag.String("s", "", "") is most likely an error; consider using flag.StringVar`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Uint("u", 0, "") is most likely an error; consider using flag.UintVar */
	_ = *flag.Uint("u", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Uint("u", 0, "") is most likely an error; consider using flag.UintVar`) diag("commentFormatting: put a space between `//` and comment text")

	/*! immediate deref in *flag.Uint64("u64", 0, "") is most likely an error; consider using flag.Uint64Var */
	_ = *flag.Uint64("u64", 0, "") //@ diag(`flagDeref: immediate deref in *flag.Uint64("u64", 0, "") is most likely an error; consider using flag.Uint64Var`) diag("commentFormatting: put a space between `//` and comment text")
}
