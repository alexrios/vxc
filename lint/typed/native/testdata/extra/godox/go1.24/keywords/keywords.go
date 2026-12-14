package keywords

// TODO: a keyword with a colon after it.
// BUG(alice): a keyword with a parenthesis after it.
// fixme lowercase is matched too.
// TODO fixed after a space.
//TODO without a space after the slashes.
// TODO
// BUG
// TODOs is not a keyword.
// TODO1 is not a keyword either.
// TODOé is not a keyword.
// not at the start: TODO.
// todo: a short line is kept
//
//   Indented   TODO after many spaces, counted after trimming.
// this comment is not a keyword and is long enough to be cut at forty bytes.
// TODO this comment is a keyword and is long enough to be cut at forty bytes.

/*
TODO inside a block comment, first line.

	BUG in the second line of a block comment.

plain text in the third line.
FIXME in the fourth line, after the first three.
*/
func f() {
	/* FIXME on a single block line */
	_ = 1 // TODO trailing comment after code.
}

// Keywords in a string are not comments: "TODO".
var s = "// TODO inside a string literal"
