// Package internal contains internal types for stdlibdoclink checker.
package internal

import (
	_ "embed"
)

// SymbolKind represents the kind of a symbol in the standard library.
type SymbolKind string

const (
	// SymbolKindNA is the symbol kind na.
	SymbolKindNA SymbolKind = ""
	// SymbolKindConst is the symbol kind const.
	SymbolKindConst SymbolKind = "c"
	// SymbolKindVar is the symbol kind var.
	SymbolKindVar SymbolKind = "v"
	// SymbolKindFunc is the symbol kind func.
	SymbolKindFunc SymbolKind = "f"
	// SymbolKindMethod is the symbol kind method.
	SymbolKindMethod SymbolKind = "m"
	// SymbolKindType is the symbol kind type.
	SymbolKindType SymbolKind = "t"
)

// StdlibPackage represents a standard library package with its path, name, and
// symbols.
type StdlibPackage struct {
	Path    string                `json:"path"`
	Name    string                `json:"name"`
	Symbols map[string]SymbolKind `json:"symbols"`
}

// Stdlib represents a collection of standard library packages.
type Stdlib map[string]*StdlibPackage
