package testdata

type (
	_          struct{}
	TéstStruct struct{}   //@ diag(re`identifier "TéstStruct" contain non-ASCII character: U\+00E9 'é'`)
	TéstAlias  = struct{} //@ diag(re`identifier "TéstAlias" contain non-ASCII character: U\+00E9 'é'`)

	_[_ any]           struct{}
	_[TéstGeneric any] struct{} //@ diag(re`identifier "TéstGeneric" contain non-ASCII character: U\+00E9 'é'`)
)

func _[TéstGeneric any]() {} //@ diag(re`identifier "TéstGeneric" contain non-ASCII character: U\+00E9 'é'`)
