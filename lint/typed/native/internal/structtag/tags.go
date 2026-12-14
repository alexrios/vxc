// Package structtag parses struct tags for tagalign, after github.com/alfatraining/structtag.
package structtag

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
)

// ErrNoTags reports a non-empty tag that holds no key:value pair.
var ErrNoTags = errors.New("struct tag holds no pairs")

var (
	errTagSyntax      = errors.New("bad syntax for struct tag pair")
	errTagKeySyntax   = errors.New("bad syntax for struct tag key")
	errTagValueSyntax = errors.New("bad syntax for struct tag value")
)

// Tags is the tags.
type Tags struct {
	tags []*Tag
}

// Tag is the tag.
type Tag struct {
	Key string

	Value string
}

// Parse parses a single struct field tag and returns the set of tags.
func Parse(tag string) (*Tags, error) {
	var tags []*Tag

	hasTag := tag != ""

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

		if i == 0 {
			return nil, errTagKeySyntax
		}
		if i+1 >= len(tag) || tag[i] != ':' {
			return nil, errTagSyntax
		}
		if tag[i+1] != '"' {
			return nil, errTagValueSyntax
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
			return nil, errTagValueSyntax
		}

		qvalue := tag[:i+1]
		tag = tag[i+1:]

		value, err := strconv.Unquote(qvalue)
		if err != nil {
			return nil, errTagValueSyntax
		}

		tags = append(tags, &Tag{
			Key:   key,
			Value: value,
		})
	}

	if hasTag && len(tags) == 0 {
		return nil, ErrNoTags
	}

	return &Tags{
		tags: tags,
	}, nil
}

// Tags returns a slice of tags. The order is the original tag order.
func (t *Tags) Tags() []*Tag {
	return t.tags
}

// String reassembles the tags into a valid literal tag field representation
func (t *Tags) String() string {
	tags := t.Tags()
	if len(tags) == 0 {
		return ""
	}

	var buf bytes.Buffer
	for i, tag := range t.Tags() {
		buf.WriteString(tag.String())
		if i != len(tags)-1 {
			buf.WriteString(" ")
		}
	}
	return buf.String()
}

// String reassembles the tag into a valid tag field representation
func (t *Tag) String() string {
	return fmt.Sprintf(`%s:%q`, t.Key, t.Value)
}

// Len is the len.
func (t *Tags) Len() int {
	return len(t.tags)
}
