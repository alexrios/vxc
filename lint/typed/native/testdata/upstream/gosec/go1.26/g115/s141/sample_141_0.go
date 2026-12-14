package main

const maxByte = 255

func sanitize(malformed string) []byte {
	asRunes := []rune(malformed)
	final := make([]byte, len(asRunes))
	for i, r := range asRunes {
		if r > maxByte {
			continue
		}
		final[i] = byte(r)
	}
	return final
}
