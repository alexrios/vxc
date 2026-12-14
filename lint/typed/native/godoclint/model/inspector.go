package model

import (
	"go/ast"
	"go/doc/comment"

	"golang.org/x/tools/go/analysis"
)

// Inspector implements the godoc-lint pre-run inspector.
type Inspector interface {
	GetAnalyzer() *analysis.Analyzer
}

// InspectorResult is the analysis result of the pre-run inspector.
type InspectorResult struct {
	Files map[*ast.File]*FileInspection
}

// FileInspection represents the inspection result for a single file.
type FileInspection struct {
	DisabledRules InspectorResultDisableRules

	PackageDoc *CommentGroup

	SymbolDecl []SymbolDecl
}

// InspectorResultDisableRules contains the list of disabled rules.
type InspectorResultDisableRules struct {
	All bool

	Rules RuleSet
}

// SymbolDeclKind is the enum type for the symbol declarations.
type SymbolDeclKind string

const (
	// SymbolDeclKindBad represents an unknown declaration kind.
	SymbolDeclKindBad SymbolDeclKind = "bad"

	// SymbolDeclKindFunc represents a function declaration kind.
	SymbolDeclKindFunc SymbolDeclKind = "func"

	// SymbolDeclKindConst represents a const declaration kind.
	SymbolDeclKindConst SymbolDeclKind = "const"

	// SymbolDeclKindType represents a type declaration kind.
	SymbolDeclKindType SymbolDeclKind = "type"

	// SymbolDeclKindVar represents a var declaration kind.
	SymbolDeclKindVar SymbolDeclKind = "var"
)

// SymbolDecl represents symbols declared in the package file.
type SymbolDecl struct {
	Decl ast.Decl

	Kind SymbolDeclKind

	IsTypeAlias bool

	IsMethod bool

	Name string

	Ident *ast.Ident

	MethodRecvBaseTypeName string

	MultiNameDecl bool

	MultiNameIndex int

	MultiSpecDecl bool

	MultiSpecIndex int

	Doc *CommentGroup

	TrailingDoc *CommentGroup

	ParentDoc *CommentGroup
}

// CommentGroup represents an [ast.CommentGroup] and its parsed godoc instance.
type CommentGroup struct {
	CG ast.CommentGroup

	Parsed comment.Doc

	Text string

	DisabledRules InspectorResultDisableRules
}
