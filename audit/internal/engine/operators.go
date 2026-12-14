package engine

import (
	"fmt"
	"slices"
	"strings"
)

// Operator names accepted by ParseOperators.
const (
	Extreme  = "extreme"
	Cond     = "cond"
	Boundary = "boundary"
	Arith    = "arith"
	Logic    = "logic"
	IncDec   = "incdec"
	All      = "all"
)

// Operator classes of the gremlins, go-mutesting and Gorgon families.
const (
	InvertNegatives       = "invert-negatives"
	InvertAssignments     = "invert-assignments"
	InvertBitwise         = "invert-bitwise"
	InvertBwassign        = "invert-bwassign"
	InvertLoopctrl        = "invert-loopctrl"
	RemoveSelfAssignments = "remove-self-assignments"
	StatementRemove       = "statement-remove"
	BranchIf              = "branch-if"
	BranchElse            = "branch-else"
	BranchCase            = "branch-case"
	ExpressionRemove      = "expression-remove"
	LoopBreak             = "loop-break"
	LoopCondition         = "loop-condition"
	NumbersIncrementer    = "numbers-incrementer"
	NumbersDecrementer    = "numbers-decrementer"
	ReturnZero            = "return-zero"
	DeferRemoval          = "defer-removal"
	CallRemoval           = "call-removal"
	ErrorCheckRemoval     = "error-check-removal"
	IfTrue                = "if-true"
	IfFalse               = "if-false"
	SwitchDefaultRemoval  = "switch-default-removal"
	CaseSwap              = "case-swap"
	GoroutineRemoval      = "goroutine-removal"
	PanicRemoval          = "panic-removal"
	ConstReplacement      = "const-replacement"
	EarlyReturnRemoval    = "early-return-removal"
	AssignCompound        = "assign-compound"
	NilCheckRemoval       = "nil-check-removal"
	LoopBodyRemoval       = "loop-body-removal"
	LoopBreakFirst        = "loop-break-first"
	VariableReplacement   = "variable-replacement"
	ArithFlip             = "arith-flip"
	BinaryMath            = "binary-math"
	UnaryPlus             = "unary-plus"
	IfNegate              = "if-negate"
	ForTrue               = "for-true"
	ErrorReturnNil        = "error-return-nil"
	ZeroLiteral           = "zero-return"
	CaseBodySwap          = "case-body-swap"
)

var operatorOrder = []string{
	Extreme, Cond, Boundary, Arith, Logic, IncDec,
	InvertNegatives, UnaryPlus, InvertAssignments, InvertBitwise, ArithFlip, BinaryMath, InvertBwassign, InvertLoopctrl, RemoveSelfAssignments,
	StatementRemove, BranchIf, BranchElse, BranchCase, ExpressionRemove, LoopBreak, LoopCondition, NumbersIncrementer, NumbersDecrementer,
	ReturnZero, DeferRemoval, CallRemoval, ErrorCheckRemoval, IfTrue, IfFalse, IfNegate, ForTrue, ErrorReturnNil, ZeroLiteral, SwitchDefaultRemoval, CaseSwap, CaseBodySwap, GoroutineRemoval, PanicRemoval, ConstReplacement, EarlyReturnRemoval, AssignCompound,
	NilCheckRemoval, LoopBodyRemoval, LoopBreakFirst, VariableReplacement,
}

const classicOperators = 6

// DefaultOperators is the default set of -operators: the union of the gremlins defaults and every class Gorgon's default (all) maps to.
const DefaultOperators = "extreme,cond,boundary,arith,logic,incdec,invert-negatives,invert-assignments,invert-loopctrl,return-zero,defer-removal,call-removal,error-check-removal,if-true,if-false,switch-default-removal,goroutine-removal,panic-removal,const-replacement,early-return-removal,assign-compound,nil-check-removal,loop-body-removal,loop-break-first,variable-replacement,arith-flip,binary-math,unary-plus,if-negate,for-true,loop-condition,error-return-nil,zero-return,case-body-swap"

// OpSet is a set of mutation operator names.
type OpSet map[string]bool

// ValidateOperators reports whether spec is a comma-separated list of known operator classes, or all.
func ValidateOperators(spec string) error {
	_, err := ParseOperators(spec)
	return err
}

// ParseOperators turns a comma-separated operator list into a set; an empty list selects extreme.
func ParseOperators(spec string) (OpSet, error) {
	set := OpSet{}
	for _, name := range strings.Split(spec, ",") {
		name = strings.TrimSpace(name)
		switch {
		case name == "":
		case name == All:
			for _, op := range operatorOrder {
				set[op] = true
			}
		case slices.Contains(operatorOrder, name):
			set[name] = true
		default:
			return nil, fmt.Errorf("operator %q: want %s or %s", name, strings.Join(operatorOrder, ", "), All)
		}
	}
	if len(set) == 0 {
		set[Extreme] = true
	}
	return set, nil
}

// Rank orders operators for nesting: lower ranks wrap outermost.
func Rank(name string) int {
	if i := slices.Index(operatorOrder, name); i >= 0 {
		return i
	}
	return len(operatorOrder)
}

// Canonical lists the set's operators in fixed order, comma-separated.
func (s OpSet) Canonical() string {
	var names []string
	for _, op := range operatorOrder {
		if s[op] {
			names = append(names, op)
		}
	}
	return strings.Join(names, ",")
}

// Expression reports whether the set holds any operator other than extreme.
func (s OpSet) Expression() bool {
	for _, op := range operatorOrder[1:] {
		if s[op] {
			return true
		}
	}
	return false
}

// Typed reports whether the set holds an operator that needs type information.
func (s OpSet) Typed() bool {
	if s[Arith] {
		return true
	}
	return s.Extended()
}

// Extended reports whether the set holds an operator beyond the six classic ones.
func (s OpSet) Extended() bool {
	for _, op := range operatorOrder[classicOperators:] {
		if s[op] {
			return true
		}
	}
	return false
}

// Everything returns every operator except extreme, the set the oracle and the generator re-collect sites with.
func Everything() OpSet {
	set := OpSet{}
	for _, op := range operatorOrder[1:] {
		set[op] = true
	}
	return set
}

// Classic reports whether name is one of the six original operator classes.
func Classic(name string) bool {
	i := slices.Index(operatorOrder, name)
	return i >= 0 && i < classicOperators
}
