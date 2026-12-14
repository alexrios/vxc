package godot

// Settings contains linter settings.
type Settings struct {
	Scope Scope

	Exclude []string

	Period bool

	Capital bool
}

// Scope sets which comments should be checked.
type Scope string

const (
	// DeclScope is for top level declaration comments.
	DeclScope Scope = "declarations"

	// TopLevelScope is for all top level comments.
	TopLevelScope Scope = "toplevel"

	// NoInlineScope is for all except inline comments.
	NoInlineScope Scope = "noinline"

	// AllScope is for all comments.
	AllScope Scope = "all"
)
