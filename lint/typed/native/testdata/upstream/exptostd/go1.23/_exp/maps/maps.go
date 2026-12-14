package maps

func Keys[M ~map[K]V, K comparable, V any](m M) []K { return nil }

func Values[M ~map[K]V, K comparable, V any](m M) []V { return nil }

func Equal[M1, M2 ~map[K]V, K, V comparable](m1 M1, m2 M2) bool { return true }

func EqualFunc[M1 ~map[K]V1, M2 ~map[K]V2, K comparable, V1, V2 any](m1 M1, m2 M2, eq func(V1, V2) bool) bool {
	return true
}

func Clone[M ~map[K]V, K comparable, V any](m M) M { return m }

func Copy[M1 ~map[K]V, M2 ~map[K]V, K comparable, V any](dst M1, src M2) {}

func DeleteFunc[M ~map[K]V, K comparable, V any](m M, del func(K, V) bool) {}

func Clear[M ~map[K]V, K comparable, V any](m M) {}
