package main

func process(runes []rune) []byte {
	out := make([]byte, 0, len(runes))
	for _, r := range runes {
		if r > 255 {
			continue
		}
		out = append(out, byte(r)) //@ diag("G115: integer overflow conversion rune -> byte")
	}
	return out
}
