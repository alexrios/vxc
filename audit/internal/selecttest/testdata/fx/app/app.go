package app

import "example.com/fx/core"

var Offset = 1

func Volume(n int) int {
	return core.Quad(n) + Offset
}

func Area(w, h int) int {
	return core.Double(w) * core.Triple(h)
}
