// Package matcher is part of the ginkgolinter translation.
package matcher

import "github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"

// BeIdenticalToMatcher is the be identical to matcher of a gomega matcher.
type BeIdenticalToMatcher struct {
	value.Value
}

// Type is the kind of an expression.
func (BeIdenticalToMatcher) Type() Type {
	return BeIdenticalToMatcherType
}

// MatcherName returns the matcher name.
func (BeIdenticalToMatcher) MatcherName() string {
	return beIdenticalTo
}

// BeEquivalentToMatcher is the be equivalent to matcher of a gomega matcher.
type BeEquivalentToMatcher struct {
	value.Value
}

// Type is the kind of an expression.
func (BeEquivalentToMatcher) Type() Type {
	return BeEquivalentToMatcherType
}

// MatcherName returns the matcher name.
func (BeEquivalentToMatcher) MatcherName() string {
	return beEquivalentTo
}

// BeZeroMatcher is the be zero matcher of a gomega matcher.
type BeZeroMatcher struct{}

// Type is the kind of an expression.
func (BeZeroMatcher) Type() Type {
	return BeZeroMatcherType
}

// MatcherName returns the matcher name.
func (BeZeroMatcher) MatcherName() string {
	return beZero
}

// BeEmptyMatcher is the be empty matcher of a gomega matcher.
type BeEmptyMatcher struct{}

// Type is the kind of an expression.
func (BeEmptyMatcher) Type() Type {
	return BeEmptyMatcherType
}

// MatcherName returns the matcher name.
func (BeEmptyMatcher) MatcherName() string {
	return beEmpty
}

// BeTrueMatcher is the be true matcher of a gomega matcher.
type BeTrueMatcher struct{}

// Type is the kind of an expression.
func (BeTrueMatcher) Type() Type {
	return BeTrueMatcherType | BoolValueTrue
}

// MatcherName returns the matcher name.
func (BeTrueMatcher) MatcherName() string {
	return beTrue
}

// BeFalseMatcher is the be false matcher of a gomega matcher.
type BeFalseMatcher struct{}

// Type is the kind of an expression.
func (BeFalseMatcher) Type() Type {
	return BeFalseMatcherType | BoolValueFalse
}

// MatcherName returns the matcher name.
func (BeFalseMatcher) MatcherName() string {
	return beFalse
}

// BeNilMatcher is the be nil matcher of a gomega matcher.
type BeNilMatcher struct{}

// Type is the kind of an expression.
func (BeNilMatcher) Type() Type {
	return BeNilMatcherType
}

// MatcherName returns the matcher name.
func (BeNilMatcher) MatcherName() string {
	return beNil
}
