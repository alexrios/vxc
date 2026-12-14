package slices

import "golang.org/x/exp/constraints"

func Equal[S ~[]E, E comparable](s1, s2 S) bool { return true }

func Index[S ~[]E, E comparable](s S, v E) int { return -1 }

func Contains[S ~[]E, E comparable](s S, v E) bool { return false }

func Sort[S ~[]E, E constraints.Ordered](x S) {}

func SortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) {}

func Max[S ~[]E, E constraints.Ordered](x S) E { var z E; return z }

func Reverse[S ~[]E, E any](s S) {}

func Clone[S ~[]E, E any](s S) S { return s }
