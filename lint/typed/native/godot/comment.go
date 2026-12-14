package godot

import "go/token"

type comment struct {
	lines []string
	text  string
	start token.Position
	decl  bool
}

type position struct {
	line   int
	column int
}
