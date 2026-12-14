package testdata

func TéstFunc() {} //@ diag(re`identifier "TéstFunc" contain non-ASCII character: U\+00E9 'é'`)

type _ interface {
	TéstFunc() //@ diag(re`identifier "TéstFunc" contain non-ASCII character: U\+00E9 'é'`)
}
