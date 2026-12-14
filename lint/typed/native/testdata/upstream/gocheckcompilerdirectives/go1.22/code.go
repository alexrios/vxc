package code

import _ "embed"

// Okay cases:

//go:generate echo hello world

//go:embed
var Value string

// go:

// Problematic cases:

// go:embed //@ diag(re"compiler directive contains space: // go:embed")

//    go:embed //@ diag(re"compiler directive contains space: //    go:embed")

//go:genrate //@ diag(re"compiler directive unrecognized: //go:genrate")

//go:fix inline
func inlined() int {
	return 6
}
