package main

func count(args ...interface{}) int {
	return len(args)
}

func interfaces() int {
	values := []interface{}{1, 2, 3}
	n := count(values)
	n += count(values...)
	n += count([]interface{}{4, 5})
	n += count(1, values)
	return n
}
