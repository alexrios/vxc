// Package reverseassertion is part of the ginkgolinter translation.
package reverseassertion

import "go/token"

var reverseLogicAssertions = map[string]string{
	"To":        "ToNot",
	"ToNot":     "To",
	"NotTo":     "To",
	"Should":    "ShouldNot",
	"ShouldNot": "Should",
}

// ChangeAssertionLogic returns the change assertion logic.
func ChangeAssertionLogic(funcName string) string {
	if revFunc, ok := reverseLogicAssertions[funcName]; ok {
		return revFunc
	}
	return funcName
}

// IsNegativeLogic reports whether negative logic.
func IsNegativeLogic(funcName string) bool {
	switch funcName {
	case "ToNot", "NotTo", "ShouldNot":
		return true
	}
	return false
}

var reverseCompareOperators = map[token.Token]token.Token{
	token.LSS: token.GTR,
	token.GTR: token.LSS,
	token.LEQ: token.GEQ,
	token.GEQ: token.LEQ,
}

// ChangeCompareOperator returns the change compare operator.
func ChangeCompareOperator(op token.Token) token.Token {
	if revOp, ok := reverseCompareOperators[op]; ok {
		return revOp
	}
	return op
}
