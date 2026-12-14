package main

func constantArithmetic(someLen int) {
	const multiple = 4
	_ = uint8(multiple - (int(someLen) % multiple))
}
