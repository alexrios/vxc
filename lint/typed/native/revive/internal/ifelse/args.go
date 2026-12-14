// Package ifelse holds the if-else analysis shared by the ported revive rules.
package ifelse

// Args contains arguments common to the early-return, indent-error-flow,
// and superfluous-else rules.
type Args struct {
	PreserveScope bool
	AllowJump     bool
}
