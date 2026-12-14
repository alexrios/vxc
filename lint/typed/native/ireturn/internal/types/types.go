package types

// IType is the kind of an interface.
type IType uint8

// The kinds of interface that ireturn tells apart.
const (
	EmptyInterface IType = 1 << iota
	AnonInterface
	ErrorInterface
	NamedInterface
	NamedStdInterface
	Generic
)
