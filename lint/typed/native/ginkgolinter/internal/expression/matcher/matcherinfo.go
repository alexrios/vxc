package matcher

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/expression/value"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegahandler"
)

// Type is the kind of an expression.
type Type uint64

const (
	// Unspecified is the unspecified.
	Unspecified Type = 1 << iota
	// EqualMatcherType is the equal matcher type of a gomega matcher.
	EqualMatcherType
	// BeZeroMatcherType is the be zero matcher type of a gomega matcher.
	BeZeroMatcherType
	// BeEmptyMatcherType is the be empty matcher type of a gomega matcher.
	BeEmptyMatcherType
	// BeTrueMatcherType is the be true matcher type of a gomega matcher.
	BeTrueMatcherType
	// BeFalseMatcherType is the be false matcher type of a gomega matcher.
	BeFalseMatcherType
	// BeNumericallyMatcherType is the be numerically matcher type of a gomega matcher.
	BeNumericallyMatcherType
	// HaveLenZeroMatcherType is the have len zero matcher type of a gomega matcher.
	HaveLenZeroMatcherType
	// BeEquivalentToMatcherType is the be equivalent to matcher type of a gomega matcher.
	BeEquivalentToMatcherType
	// BeIdenticalToMatcherType is the be identical to matcher type of a gomega matcher.
	BeIdenticalToMatcherType
	// BeNilMatcherType is the be nil matcher type of a gomega matcher.
	BeNilMatcherType
	// MatchErrorMatcherType is the match error matcher type of a gomega matcher.
	MatchErrorMatcherType
	// MultipleMatcherMatherType is the multiple matcher mather type of a gomega matcher.
	MultipleMatcherMatherType
	// HaveValueMatherType is the have value mather type of a gomega matcher.
	HaveValueMatherType
	// WithTransformMatherType returns a copy with the transform mather type.
	WithTransformMatherType
	// EqualBoolValueMatcherType is the equal bool value matcher type of a gomega matcher.
	EqualBoolValueMatcherType
	// EqualValueMatcherType is the equal value matcher type of a gomega matcher.
	EqualValueMatcherType
	// HaveOccurredMatcherType is the have occurred matcher type of a gomega matcher.
	HaveOccurredMatcherType
	// SucceedMatcherType is the succeed matcher type of a gomega matcher.
	SucceedMatcherType
	// EqualNilMatcherType is the equal nil matcher type of a gomega matcher.
	EqualNilMatcherType

	// BoolValueFalse is the bool value false.
	BoolValueFalse
	// BoolValueTrue is the bool value true.
	BoolValueTrue

	// OrMatherType is the or mather type of a gomega matcher.
	OrMatherType
	// AndMatherType is the and mather type of a gomega matcher.
	AndMatherType

	// ErrMatchWithErr is the err match with err.
	ErrMatchWithErr
	// ErrMatchWithErrFunc is the err match with err func.
	ErrMatchWithErrFunc
	// ErrMatchWithString is the err match with string.
	ErrMatchWithString
	// ErrMatchWithMatcher is the err match with matcher of a gomega matcher.
	ErrMatchWithMatcher

	// EqualZero is the equal zero.
	EqualZero
	// GreaterThanZero is the greater than zero.
	GreaterThanZero
)

// Info is the info.
type Info interface {
	Type() Type
	MatcherName() string
}

func getMatcherInfo(orig, clone *ast.CallExpr, matcherName string, pass *analysis.Pass, handler *gomegahandler.Handler) Info {
	switch matcherName {
	case equal:
		return newEqualMatcher(orig.Args[0], clone.Args[0], pass)

	case beZero:
		return &BeZeroMatcher{}

	case beEmpty:
		return &BeEmptyMatcher{}

	case beTrue:
		return &BeTrueMatcher{}

	case beFalse:
		return &BeFalseMatcher{}

	case beNil:
		return &BeNilMatcher{}

	case beNumerically:
		if len(orig.Args) == 2 {
			return newBeNumericallyMatcher(orig.Args[0], orig.Args[1], clone.Args[1], pass)
		}

	case haveLen:
		if value.GetValuer(orig.Args[0], clone.Args[0], pass).IsValueZero() {
			return &HaveLenZeroMatcher{}
		}

	case beEquivalentTo:
		return &BeEquivalentToMatcher{
			Value: value.New(orig.Args[0], clone.Args[0], pass),
		}

	case beIdenticalTo:
		return &BeIdenticalToMatcher{
			Value: value.New(orig.Args[0], clone.Args[0], pass),
		}

	case matchError:
		return newMatchErrorMatcher(orig.Args, pass)

	case haveValue:
		if nestedMatcher := getNestedMatcher(orig, clone, 0, pass, handler); nestedMatcher != nil {
			return &HaveValueMatcher{
				nested: nestedMatcher,
			}
		}

	case withTransform:
		if nestedMatcher := getNestedMatcher(orig, clone, 1, pass, handler); nestedMatcher != nil {
			return newWithTransformMatcher(orig.Args[0], nestedMatcher, pass)
		}

	case or, and:
		matcherType := MultipleMatcherMatherType
		if matcherName == or {
			matcherType |= OrMatherType
		} else {
			matcherType |= AndMatherType
		}

		if m := newMultipleMatchersMatcher(matcherType, orig.Args, clone.Args, pass, handler); m != nil {
			return m
		}

	case succeed:
		return &SucceedMatcher{}

	case haveOccurred:
		return &HaveOccurredMatcher{}
	}

	return &UnspecifiedMatcher{matcherName: matcherName}
}

// UnspecifiedMatcher is the unspecified matcher of a gomega matcher.
type UnspecifiedMatcher struct {
	matcherName string
}

// Type is the kind of an expression.
func (UnspecifiedMatcher) Type() Type {
	return Unspecified
}

// MatcherName returns the matcher name.
func (u UnspecifiedMatcher) MatcherName() string {
	return u.matcherName
}

// Is reports whether .
func (t Type) Is(other Type) bool {
	return t&other != 0
}
