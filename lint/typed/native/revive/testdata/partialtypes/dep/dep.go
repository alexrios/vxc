package dep

const EscapingKey = "escaping"
const AllowUTF8 = "allow-utf-8"

type AtomicValue[T any] struct{ value T }

func (a AtomicValue[T]) LoadOk() (T, bool) { return a.value, true }
