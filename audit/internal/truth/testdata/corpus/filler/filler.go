package filler

import (
	"errors"
	"strings"
)

var ErrEmpty = errors.New("empty input")

type Sender interface {
	Send(msg string) error
}

func Normalize(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", ErrEmpty
	}
	return s, nil
}

func Tags(s string) []string {
	return strings.Fields(s)
}

func Index(m map[string]int, key string) *int {
	v, ok := m[key]
	if !ok {
		return nil
	}
	return &v
}

func Notify(s Sender, msg string) error {
	return s.Send(strings.TrimSpace(msg))
}

func Total(xs []int) (int, error) {
	if len(xs) == 0 {
		return 0, ErrEmpty
	}
	sum := 0
	for _, x := range xs {
		sum += x
	}
	return sum, nil
}
