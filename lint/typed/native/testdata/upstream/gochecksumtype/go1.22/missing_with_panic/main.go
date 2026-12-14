package missing_with_panic

//sumtype:decl
type T interface{ sealed() }

type A struct{}

func (a *A) sealed() {}

type B struct{}

func (b *B) sealed() {}

func main() {
	switch T(nil).(type) { //@ diag(re`exhaustiveness check failed for sum type "T" .*missing cases for B`)
	case *A:
	default:
		panic("unreachable")
	}
}
