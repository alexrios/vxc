package matcher

// HaveLenZeroMatcher is the have len zero matcher of a gomega matcher.
type HaveLenZeroMatcher struct{}

// Type is the kind of an expression.
func (HaveLenZeroMatcher) Type() Type {
	return HaveLenZeroMatcherType
}

// MatcherName returns the matcher name.
func (HaveLenZeroMatcher) MatcherName() string {
	return haveLen
}
