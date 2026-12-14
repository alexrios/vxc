package main

func loopIndices(myArr []string) {
	for i := range myArr {
		_ = uint64(i)
	}
	for i := 0; i < 10; i++ {
		_ = uint64(i)
	}
}
