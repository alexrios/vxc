// Package typecheck is part of the ginkgolinter translation.
package typecheck

import (
	"go/token"
	gotypes "go/types"
	"sync"
)

var (
	errorType         = gotypes.Universe.Lookup("error").Type().Underlying().(*gotypes.Interface)
	gomegaMatcherType = sync.OnceValue(generateTheGomegaMatcherInfType)
	tbTypes           = sync.OnceValue(func() []*gotypes.Interface {
		return []*gotypes.Interface{
			tbInterface("Error", false),
			tbInterface("Errorf", true),
			tbInterface("Fatal", false),
			tbInterface("Fatalf", true),
		}
	})
)

func generateTheGomegaMatcherInfType() *gotypes.Interface {
	err := gotypes.Universe.Lookup("error").Type()
	bl := gotypes.Typ[gotypes.Bool]
	str := gotypes.Typ[gotypes.String]
	anyType := gotypes.Universe.Lookup("any").Type()

	return gotypes.NewInterfaceType([]*gotypes.Func{

		gotypes.NewFunc(token.NoPos, nil, "Match", gotypes.NewSignatureType(
			nil, nil, nil,
			gotypes.NewTuple(
				gotypes.NewVar(token.NoPos, nil, "actual", anyType),
			),
			gotypes.NewTuple(
				gotypes.NewVar(token.NoPos, nil, "", bl),
				gotypes.NewVar(token.NoPos, nil, "", err),
			), false),
		),

		gotypes.NewFunc(token.NoPos, nil, "FailureMessage", gotypes.NewSignatureType(
			nil, nil, nil,
			gotypes.NewTuple(
				gotypes.NewVar(token.NoPos, nil, "", anyType),
			),
			gotypes.NewTuple(
				gotypes.NewVar(token.NoPos, nil, "", str),
			),
			false),
		),

		gotypes.NewFunc(token.NoPos, nil, "NegatedFailureMessage", gotypes.NewSignatureType(
			nil, nil, nil,
			gotypes.NewTuple(
				gotypes.NewVar(token.NoPos, nil, "", anyType),
			),
			gotypes.NewTuple(
				gotypes.NewVar(token.NoPos, nil, "", str),
			),
			false),
		),
	}, nil).Complete()
}

// ImplementsError reports whether the type implements the error interface.
func ImplementsError(t gotypes.Type) bool {
	return gotypes.Implements(t, errorType)
}

// ImplementsGomegaMatcher reports whether the type implements the gomega matcher interface.
func ImplementsGomegaMatcher(t gotypes.Type) bool {
	return t != nil && gotypes.Implements(t, gomegaMatcherType())
}

// ImplementsTB reports whether the type implements the testing.TB methods.
func ImplementsTB(t gotypes.Type) bool {
	for _, tbType := range tbTypes() {
		if gotypes.Implements(t, tbType) {
			return true
		}
	}
	return false
}

func tbInterface(name string, printf bool) *gotypes.Interface {
	var params []*gotypes.Var
	if printf {
		params = append(params, gotypes.NewVar(0, nil, "", gotypes.Typ[gotypes.String]))
	}
	params = append(params, gotypes.NewVar(0, nil, "", gotypes.NewSlice(gotypes.Universe.Lookup("any").Type())))
	signature := gotypes.NewSignatureType(nil, nil, nil,
		gotypes.NewTuple(params...),
		gotypes.NewTuple(),
		true,
	)
	method := gotypes.NewFunc(0, nil, name, signature)
	return gotypes.NewInterfaceType([]*gotypes.Func{method}, nil).Complete()
}
