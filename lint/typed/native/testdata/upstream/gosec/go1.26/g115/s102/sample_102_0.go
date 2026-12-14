package main

type S struct{ F int }

func fieldCompareRHS(s *S) uint8 {
	// 10 < s.F -> s.F > 10
	// s.F is struct field, different SSA reads.
	if 10 < s.F && s.F < 250 {
		return uint8(s.F)
	}
	return 0
}
