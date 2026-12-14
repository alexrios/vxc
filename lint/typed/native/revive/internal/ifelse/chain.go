package ifelse

// Chain contains information about an if-else chain.
type Chain struct {
	If                   Branch
	HasElse              bool
	Else                 Branch
	HasInitializer       bool
	HasPriorNonDeviating bool
	AtBlockEnd           bool
	BlockEndKind         BranchKind
}
