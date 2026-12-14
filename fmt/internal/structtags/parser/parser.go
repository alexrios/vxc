// Package parser splits a struct tag into its key and value pairs, the way golines v0.16.0 reads a tag before it
// aligns the tags of a struct.
package parser

import (
	"errors"
	"strconv"
)

// ErrSyntax is the error of a tag that is not a list of key:"value" pairs.
var ErrSyntax = errors.New("bad syntax for struct tag")

// Filler receives each pair of a tag, in order, and holds the result.
type Filler[T any] interface {
	Fill(key, value string) error
	Data() T
}

// Tag passes every key and unquoted value of tag to f, in order, and returns f's data.
func Tag[T any](tag string, f Filler[T]) (T, error) {
	var zero T
	for tag != "" {
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			return zero, ErrSyntax
		}
		key := tag[:i]
		tag = tag[i+1:]
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			return zero, ErrSyntax
		}
		value, err := strconv.Unquote(tag[:i+1])
		if err != nil {
			return zero, err
		}
		tag = tag[i+1:]
		if err := f.Fill(key, value); err != nil {
			return zero, err
		}
	}
	return f.Data(), nil
}
