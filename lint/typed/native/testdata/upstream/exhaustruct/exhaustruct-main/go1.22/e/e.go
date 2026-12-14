//nolint:all
package e

type External struct {
	A string
	B string
	c string
}

type ExternalExcluded struct {
	A string
	B string
	c string
}

func shouldPassAnonymousExcludedStruct() {
	_ = struct { //@ diag("e.<anonymous> is missing fields A, B")
		A string
		B int
	}{}
}
