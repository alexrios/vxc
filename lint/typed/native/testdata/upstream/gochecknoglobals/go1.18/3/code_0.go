package code

func someCode() bool {
	yourVar := true
	return yourVar
}

var theVar = true //@ diag(re`theVar is a global variable`)
