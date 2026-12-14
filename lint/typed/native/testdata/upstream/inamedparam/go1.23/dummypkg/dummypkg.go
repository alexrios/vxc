package dummypkg

import "context"

type xtruct struct {
	a int
}

type Another interface {
	Get() string
}

type NamedParam interface {
	Void()

	NoArgs() string

	SingleParam(context.Context) error //@ diag(re"interface method SingleParam must have named param for type context.Context")

	WithName(ctx context.Context, number int, toggle bool, xtruct *xtruct, getter Another) (bool, error)

	WithoutName(
		context.Context, //@ diag(re"interface method WithoutName must have named param for type context.Context")
		int, //@ diag(re"interface method WithoutName must have named param for type int")
		bool, //@ diag(re"interface method WithoutName must have named param for type bool")
		xtruct, //@ diag(re"interface method WithoutName must have named param for type xtruct")
		Another, //@ diag(re"interface method WithoutName must have named param for type Another")
		struct{ b bool }, //@ diag(re"interface method WithoutName must have all named params")
	)
}
