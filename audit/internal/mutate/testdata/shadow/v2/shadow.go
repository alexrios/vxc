package shadow

import "io"

type Source struct{ data string }

func (io Source) Reader() (io.Reader, error) {
	return nil, nil
}

func Rewrite(old, new string) string {
	if old == new {
		return old
	}
	return new
}
