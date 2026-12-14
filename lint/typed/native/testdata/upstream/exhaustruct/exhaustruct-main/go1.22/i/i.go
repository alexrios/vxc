//nolint:all
package i

import (
	"example.com/e"
)

type Embedded struct {
	E string
	F string
	g string
	H string
}

type Test struct {
	A string
	B int
	C float32
	D bool
	E string `exhaustruct:"optional"`
}

type Test2 struct {
	Embedded
	External e.External
}

func shouldPassFullyDefined() {
	_ = Test{
		A: "",
		B: 0,
		C: 0.0,
		D: false,
		E: "",
	}
}

func shouldPassPointer() {
	_ = &Test{
		A: "",
		B: 0,
		C: 0.0,
		D: false,
		E: "",
	}
}

func shouldPassOnlyOptionalOmitted() {
	_ = Test{
		A: "",
		B: 0,
		C: 0.0,
		D: false,
	}
}

func shouldFailRequiredOmitted() {
	_ = Test{ //@ diag("i.Test is missing field D")
		A: "",
		B: 0,
		C: 0.0,
	}
}

func shouldPassUnnamed() {
	_ = []Test{{"", 0, 0.0, false, ""}}
}

func shouldPassEmbedded() {
	_ = Test2{
		External: e.External{
			A: "",
			B: "",
		},
		Embedded: Embedded{
			E: "",
			F: "",
			H: "",
			g: "",
		},
	}
}

func shouldFailEmbedded() {
	_ = Test2{
		External: e.External{
			A: "",
			B: "",
		},
		Embedded: Embedded{ //@ diag("Embedded is missing field g")
			E: "",
			F: "",
			H: "",
		},
	}
}

func shouldFailEmbeddedCompletelyMissing() {
	_ = Test2{ //@ diag("i.Test2 is missing field Embedded")
		External: e.External{ //@ diag("e.External is missing field B")
			A: "",
		},
	}
}

type testGenericStruct[T any] struct {
	A T
	B string
}

func shouldPassGeneric() {
	_ = testGenericStruct[int]{
		A: 42,
		B: "the answer",
	}
}

func shouldFailGeneric() {
	_ = testGenericStruct[int]{} //@ diag("i.testGenericStruct is missing fields A, B")
	_ = testGenericStruct[int]{  //@ diag("i.testGenericStruct is missing field B")
		A: 42,
	}
}

type TestExcluded struct {
	A string
	B int
}

func shouldPassExcluded() {
	_ = TestExcluded{}
}

type NotIncluded struct {
	A string
	B int
}

func shouldPassNotIncluded() {
	_ = NotIncluded{}
}

type Test3 struct {
	A string
	B int `exhaustruct:"optional"`
}

func shouldPassSlicesOfStructs() {
	_ = []Test3{
		{"a", 1},
		{A: "a"},
		{A: "b"},
	}
}

func shouldFailSlicesOfStructs() {
	_ = []Test3{
		{},       //@ diag("i.Test3 is missing field A")
		{B: 123}, //@ diag("i.Test3 is missing field A")
	}
}

func shouldPassMapOfStructs() {
	_ = map[string]Test3{
		"a": {"a", 1},
		"b": {A: "a"},
		"c": {A: "b"},
	}
}

func shouldFailMapOfStructs() {
	_ = map[string]Test3{
		"a": {},       //@ diag("i.Test3 is missing field A")
		"b": {B: 123}, //@ diag("i.Test3 is missing field A")
	}
}

func shouldPassSlice() {
	_ = []string{"a", "b"}
}

func shouldPassAnonymousStruct() {
	_ = struct {
		A string
		B int
	}{
		A: "a",
		B: 1,
	}
}

func shouldFailAnonymousStructUnfilled() {
	_ = struct { //@ diag("i.<anonymous> is missing field A")
		A string
		B int
	}{
		B: 1,
	}
}

type TestAlias Test
type TestAliasAlias TestAlias
type TestExcludedAlias TestExcluded

func shouldFailTypeAliases() {
	_ = TestAlias{}         //@ diag("i.TestAlias is missing fields A, B, C, D")
	_ = TestAliasAlias{}    //@ diag("i.TestAliasAlias is missing fields A, B, C, D")
	_ = TestExcludedAlias{} //@ diag("i.TestExcludedAlias is missing fields A, B")
}

type TestAliasExcluded TestAlias

func shouldSucceedExcludedAliases() {
	_ = TestAliasExcluded{}
}

type TestExternalAlias e.External
type TestExternalAliasAlias TestExternalAlias
type TestExternalExcludedAlias e.ExternalExcluded

func shouldFailExternalTypeAliases() {
	_ = TestExternalAlias{}         //@ diag("i.TestExternalAlias is missing fields A, B")
	_ = TestExternalAliasAlias{}    //@ diag("i.TestExternalAliasAlias is missing fields A, B")
	_ = TestExternalExcludedAlias{} //@ diag("i.TestExternalExcludedAlias is missing fields A, B")
}

type TestSynonym = Test
type TestSynonymSynonym = TestSynonym
type TestSynonymAlias TestSynonym
type TestSynonymExcluded = Test

func shouldFailTypeSynonyms() {
	_ = TestSynonym{}         //@ diag("i.Test is missing fields A, B, C, D")
	_ = TestSynonymSynonym{}  //@ diag("i.Test is missing fields A, B, C, D")
	_ = TestSynonymAlias{}    //@ diag("i.TestSynonymAlias is missing fields A, B, C, D")
	_ = TestSynonymExcluded{} //@ diag("i.Test is missing fields A, B, C, D")
}

type TestExternalSynonym = e.External
type TestExternalSynonymSynonym = TestExternalSynonym
type TestExternalExcludedSynonym = e.ExternalExcluded

func shouldFailExternalTypeSynonyms() {
	_ = TestExternalSynonym{}        //@ diag("e.External is missing fields A, B")
	_ = TestExternalSynonymSynonym{} //@ diag("e.External is missing fields A, B")
}

func shouldSucceedExcludedSynonyms() {
	_ = TestExternalExcludedSynonym{}
}
