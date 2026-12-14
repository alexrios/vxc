package main

import "math/rand/v2"

func main() {
	u := rand.Uint() // bad //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	println(u)
	p := rand.Perm(10) // bad //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	println(len(p))
	f := rand.ExpFloat64() // bad //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
	println(f)
	nums := []int{1, 2, 3}
	rand.Shuffle(len(nums), func(i, j int) { // bad //@ diag("G404: Use of weak random number generator (math/rand or math/rand/v2 instead of crypto/rand)")
		nums[i], nums[j] = nums[j], nums[i]
	})
	println(nums[0])
}
