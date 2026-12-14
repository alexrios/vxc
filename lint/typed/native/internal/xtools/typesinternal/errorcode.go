// Code generated from golang.org/x/tools@v0.52.0/internal/typesinternal/errorcode.go; DO NOT EDIT.

// Copyright 2020 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package typesinternal

//go:generate stringer -type=ErrorCode

type ErrorCode int

const (
	InvalidSyntaxTree ErrorCode = -1
)

const (
	_ ErrorCode = iota

	Test

	BlankPkgName

	MismatchedPkgName

	InvalidPkgUse

	BadImportPath

	BrokenImport

	ImportCRenamed

	UnusedImport

	InvalidInitCycle

	DuplicateDecl

	InvalidDeclCycle

	InvalidTypeCycle

	InvalidConstInit

	InvalidConstVal

	InvalidConstType

	UntypedNilUse

	WrongAssignCount

	UnassignableOperand

	NoNewVar

	MultiValAssignOp

	InvalidIfaceAssign

	InvalidChanAssign

	IncompatibleAssign

	UnaddressableFieldAssign

	NotAType

	InvalidArrayLen

	BlankIfaceMethod

	IncomparableMapKey

	InvalidIfaceEmbed

	InvalidPtrEmbed

	BadRecv

	InvalidRecv

	DuplicateFieldAndMethod

	DuplicateMethod

	InvalidBlank

	InvalidIota

	MissingInitBody

	InvalidInitSig

	InvalidInitDecl

	InvalidMainDecl

	TooManyValues

	NotAnExpr

	TruncatedFloat

	NumericOverflow

	UndefinedOp

	MismatchedTypes

	DivByZero

	NonNumericIncDec

	UnaddressableOperand

	InvalidIndirection

	NonIndexableOperand

	InvalidIndex

	SwappedSliceIndices

	NonSliceableOperand

	InvalidSliceExpr

	InvalidShiftCount

	InvalidShiftOperand

	InvalidReceive

	InvalidSend

	DuplicateLitKey

	MissingLitKey

	InvalidLitIndex

	OversizeArrayLit

	MixedStructLit

	InvalidStructLit

	MissingLitField

	DuplicateLitField

	UnexportedLitField

	InvalidLitField

	UntypedLit

	InvalidLit

	AmbiguousSelector

	UndeclaredImportedName

	UnexportedName

	UndeclaredName

	MissingFieldOrMethod

	BadDotDotDotSyntax

	NonVariadicDotDotDot

	MisplacedDotDotDot

	InvalidDotDotDotOperand

	InvalidDotDotDot

	UncalledBuiltin

	InvalidAppend

	InvalidCap

	InvalidClose

	InvalidCopy

	InvalidComplex

	InvalidDelete

	InvalidImag

	InvalidLen

	SwappedMakeArgs

	InvalidMake

	InvalidReal

	InvalidAssert

	ImpossibleAssert

	InvalidConversion

	InvalidUntypedConversion

	BadOffsetofSyntax

	InvalidOffsetof

	UnusedExpr

	UnusedVar

	MissingReturn

	WrongResultCount

	OutOfScopeResult

	InvalidCond

	InvalidPostDecl

	InvalidChanRange

	InvalidIterVar

	InvalidRangeExpr

	MisplacedBreak

	MisplacedContinue

	MisplacedFallthrough

	DuplicateCase

	DuplicateDefault

	BadTypeKeyword

	InvalidTypeSwitch

	InvalidExprSwitch

	InvalidSelectCase

	UndeclaredLabel

	DuplicateLabel

	MisplacedLabel

	UnusedLabel

	JumpOverDecl

	JumpIntoBlock

	InvalidMethodExpr

	WrongArgCount

	InvalidCall

	UnusedResults

	InvalidDefer

	InvalidGo

	BadDecl

	RepeatedDecl

	InvalidUnsafeAdd

	InvalidUnsafeSlice

	UnsupportedFeature

	NotAGenericType

	WrongTypeArgCount

	CannotInferTypeArgs

	InvalidTypeArg

	InvalidInstanceCycle

	InvalidUnion

	MisplacedConstraintIface

	InvalidMethodTypeParams

	MisplacedTypeParam

	InvalidUnsafeSliceData

	InvalidUnsafeString

	_
)
