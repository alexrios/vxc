package main // want package:"found"

func main() {
	println("hi") //@ diag(re`call of println`)
	print("hi")   // not a call of println
}

func println(s string) {} // want println:"found"
