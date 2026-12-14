package rules

import (
	"maps"
	"slices"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
)

var constructors = sync.OnceValue(func() map[string]func() lint.Rule {
	return map[string]func() lint.Rule{
		"add-constant":                    func() lint.Rule { return &AddConstantRule{} },
		"argument-limit":                  func() lint.Rule { return &ArgumentsLimitRule{} },
		"atomic":                          func() lint.Rule { return &AtomicRule{} },
		"banned-characters":               func() lint.Rule { return &BannedCharsRule{} },
		"bare-return":                     func() lint.Rule { return &BareReturnRule{} },
		"blank-imports":                   func() lint.Rule { return &BlankImportsRule{} },
		"bool-literal-in-expr":            func() lint.Rule { return &BoolLiteralRule{} },
		"call-to-gc":                      func() lint.Rule { return &CallToGCRule{} },
		"cognitive-complexity":            func() lint.Rule { return &CognitiveComplexityRule{} },
		"comment-spacings":                func() lint.Rule { return &CommentSpacingsRule{} },
		"comments-density":                func() lint.Rule { return &CommentsDensityRule{} },
		"confusing-naming":                func() lint.Rule { return &ConfusingNamingRule{} },
		"confusing-results":               func() lint.Rule { return &ConfusingResultsRule{} },
		"constant-logical-expr":           func() lint.Rule { return &ConstantLogicalExprRule{} },
		"context-as-argument":             func() lint.Rule { return &ContextAsArgumentRule{} },
		"context-keys-type":               func() lint.Rule { return &ContextKeysType{} },
		"cyclomatic":                      func() lint.Rule { return &CyclomaticRule{} },
		"datarace":                        func() lint.Rule { return &DataRaceRule{} },
		"deep-exit":                       func() lint.Rule { return &DeepExitRule{} },
		"defer":                           func() lint.Rule { return &DeferRule{} },
		"dot-imports":                     func() lint.Rule { return &DotImportsRule{} },
		"duplicated-imports":              func() lint.Rule { return &DuplicatedImportsRule{} },
		"early-return":                    func() lint.Rule { return &EarlyReturnRule{} },
		"empty-block":                     func() lint.Rule { return &EmptyBlockRule{} },
		"empty-lines":                     func() lint.Rule { return &EmptyLinesRule{} },
		"enforce-map-style":               func() lint.Rule { return &EnforceMapStyleRule{} },
		"enforce-repeated-arg-type-style": func() lint.Rule { return &EnforceRepeatedArgTypeStyleRule{} },
		"enforce-slice-style":             func() lint.Rule { return &EnforceSliceStyleRule{} },
		"enforce-switch-style":            func() lint.Rule { return &EnforceSwitchStyleRule{} },
		"epoch-naming":                    func() lint.Rule { return &EpochNamingRule{} },
		"error-naming":                    func() lint.Rule { return &ErrorNamingRule{} },
		"error-return":                    func() lint.Rule { return &ErrorReturnRule{} },
		"error-strings":                   func() lint.Rule { return &ErrorStringsRule{} },
		"errorf":                          func() lint.Rule { return &ErrorfRule{} },
		"exported":                        func() lint.Rule { return &ExportedRule{} },
		"file-header":                     func() lint.Rule { return &FileHeaderRule{} },
		"file-length-limit":               func() lint.Rule { return &FileLengthLimitRule{} },
		"filename-format":                 func() lint.Rule { return &FilenameFormatRule{} },
		"flag-parameter":                  func() lint.Rule { return &FlagParamRule{} },
		"forbidden-call-in-wg-go":         func() lint.Rule { return &ForbiddenCallInWgGoRule{} },
		"function-length":                 func() lint.Rule { return &FunctionLength{} },
		"function-result-limit":           func() lint.Rule { return &FunctionResultsLimitRule{} },
		"get-return":                      func() lint.Rule { return &GetReturnRule{} },
		"identical-branches":              func() lint.Rule { return &IdenticalBranchesRule{} },
		"identical-ifelseif-branches":     func() lint.Rule { return &IdenticalIfElseIfBranchesRule{} },
		"identical-ifelseif-conditions":   func() lint.Rule { return &IdenticalIfElseIfConditionsRule{} },
		"identical-switch-branches":       func() lint.Rule { return &IdenticalSwitchBranchesRule{} },
		"identical-switch-conditions":     func() lint.Rule { return &IdenticalSwitchConditionsRule{} },
		"if-return":                       func() lint.Rule { return &IfReturnRule{} },
		"import-alias-naming":             func() lint.Rule { return &ImportAliasNamingRule{} },
		"import-shadowing":                func() lint.Rule { return &ImportShadowingRule{} },
		"imports-blocklist":               func() lint.Rule { return &ImportsBlocklistRule{} },
		"increment-decrement":             func() lint.Rule { return &IncrementDecrementRule{} },
		"indent-error-flow":               func() lint.Rule { return &IndentErrorFlowRule{} },
		"inefficient-map-lookup":          func() lint.Rule { return &InefficientMapLookupRule{} },
		"line-length-limit":               func() lint.Rule { return &LineLengthLimitRule{} },
		"marshal-receiver":                func() lint.Rule { return &MarshalReceiverRule{} },
		"max-control-nesting":             func() lint.Rule { return &MaxControlNestingRule{} },
		"max-public-structs":              func() lint.Rule { return &MaxPublicStructsRule{} },
		"modifies-parameter":              func() lint.Rule { return &ModifiesParamRule{} },
		"modifies-value-receiver":         func() lint.Rule { return &ModifiesValRecRule{} },
		"multiline-if-init":               func() lint.Rule { return &MultilineIfInitRule{} },
		"nested-structs":                  func() lint.Rule { return &NestedStructs{} },
		"optimize-operands-order":         func() lint.Rule { return &OptimizeOperandsOrderRule{} },
		"package-comments":                func() lint.Rule { return &PackageCommentsRule{} },
		"package-directory-mismatch":      func() lint.Rule { return &PackageDirectoryMismatchRule{} },
		"package-naming":                  func() lint.Rule { return &PackageNamingRule{} },
		"range":                           func() lint.Rule { return &RangeRule{} },
		"range-val-address":               func() lint.Rule { return &RangeValAddress{} },
		"range-val-in-closure":            func() lint.Rule { return &RangeValInClosureRule{} },
		"receiver-naming":                 func() lint.Rule { return &ReceiverNamingRule{} },
		"redefines-builtin-id":            func() lint.Rule { return &RedefinesBuiltinIDRule{} },
		"redundant-build-tag":             func() lint.Rule { return &RedundantBuildTagRule{} },
		"redundant-import-alias":          func() lint.Rule { return &RedundantImportAlias{} },
		"redundant-test-main-exit":        func() lint.Rule { return &RedundantTestMainExitRule{} },
		"string-format":                   func() lint.Rule { return &StringFormatRule{} },
		"string-of-int":                   func() lint.Rule { return &StringOfIntRule{} },
		"struct-tag":                      func() lint.Rule { return &StructTagRule{} },
		"superfluous-else":                func() lint.Rule { return &SuperfluousElseRule{} },
		"time-date":                       func() lint.Rule { return &TimeDateRule{} },
		"time-equal":                      func() lint.Rule { return &TimeEqualRule{} },
		"time-naming":                     func() lint.Rule { return &TimeNamingRule{} },
		"unchecked-type-assertion":        func() lint.Rule { return &UncheckedTypeAssertionRule{} },
		"unconditional-recursion":         func() lint.Rule { return &UnconditionalRecursionRule{} },
		"unexported-naming":               func() lint.Rule { return &UnexportedNamingRule{} },
		"unexported-return":               func() lint.Rule { return &UnexportedReturnRule{} },
		"unhandled-error":                 func() lint.Rule { return &UnhandledErrorRule{} },
		"unnecessary-format":              func() lint.Rule { return &UnnecessaryFormatRule{} },
		"unnecessary-if":                  func() lint.Rule { return &UnnecessaryIfRule{} },
		"unnecessary-stmt":                func() lint.Rule { return &UnnecessaryStmtRule{} },
		"unreachable-code":                func() lint.Rule { return &UnreachableCodeRule{} },
		"unsecure-url-scheme":             func() lint.Rule { return &UnsecureURLSchemeRule{} },
		"unused-parameter":                func() lint.Rule { return &UnusedParamRule{} },
		"unused-receiver":                 func() lint.Rule { return &UnusedReceiverRule{} },
		"use-any":                         func() lint.Rule { return &UseAnyRule{} },
		"use-errors-new":                  func() lint.Rule { return &UseErrorsNewRule{} },
		"use-fmt-print":                   func() lint.Rule { return &UseFmtPrintRule{} },
		"use-slices-concat":               func() lint.Rule { return &UseSlicesConcatRule{} },
		"use-slices-sort":                 func() lint.Rule { return &UseSlicesSort{} },
		"use-waitgroup-go":                func() lint.Rule { return &UseWaitGroupGoRule{} },
		"useless-break":                   func() lint.Rule { return &UselessBreak{} },
		"useless-fallthrough":             func() lint.Rule { return &UselessFallthroughRule{} },
		"var-declaration":                 func() lint.Rule { return &VarDeclarationsRule{} },
		"var-naming":                      func() lint.Rule { return &VarNamingRule{} },
		"waitgroup-by-value":              func() lint.Rule { return &WaitGroupByValueRule{} },
	}
})

// New returns a fresh rule of a ported name, and false for an unknown name.
func New(name string) (lint.Rule, bool) {
	c, ok := constructors()[name]
	if !ok {
		return nil, false
	}
	return c(), true
}

// Names returns the ported rule names in order.
func Names() []string { return slices.Sorted(maps.Keys(constructors())) }
