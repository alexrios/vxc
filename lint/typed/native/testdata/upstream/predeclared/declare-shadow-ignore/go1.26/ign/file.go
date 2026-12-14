package rune

func copy(dst, src string) {} //@ diag(re`^copy: shadows predeclared identifier$`), diag(re`^copy: same name as predeclared identifier$`)

type (
	complex struct{}
	nil     = func() //@ diag(re`^nil: shadows predeclared identifier$`), diag(re`^nil: same name as predeclared identifier$`)
)

func f1() {
	const rune = 0 //@ diag(re`^rune: same name as predeclared identifier$`), diag(re`^rune: shadows predeclared identifier$`)
	const (
		int64 = 8 //@ diag(re`^int64: shadows predeclared identifier$`), diag(re`^int64: same name as predeclared identifier$`)
		max   = 4096
	)
	var (
		len, cap = 16, 32                   //@ diag(re`^cap: shadows predeclared identifier$`), diag(re`^cap: same name as predeclared identifier$`)
		print    = func(any interface{}) {} //@ diag(re`^any: shadows predeclared identifier$`), diag(re`^any: same name as predeclared identifier$`)
	)

	_, _ = len, cap
	_ = print
}
