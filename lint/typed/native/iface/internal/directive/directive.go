// Package directive reads the iface:ignore directives of github.com/uudashr/iface v1.5.3, owned by vxc.
package directive

import (
	"go/ast"
	"slices"
	"strings"
)

// Ignore lists the analyzers a //iface:ignore directive silences; an empty list silences all of them.
type Ignore struct {
	Names []string
}

// ParseIgnore reads the //iface:ignore directive of doc, or returns nil when there is none.
func ParseIgnore(doc *ast.CommentGroup) *Ignore {
	if doc == nil {
		return nil
	}

	for _, comment := range doc.List {
		text := strings.TrimSpace(comment.Text)
		if text == "//iface:ignore" {
			return &Ignore{}
		}

		if val, found := strings.CutPrefix(text, "//iface:ignore="); found {
			val = strings.TrimSpace(val)
			if val == "" {
				return &Ignore{}
			}

			names := strings.Split(val, ",")
			if len(names) == 0 {
				continue
			}

			for i, name := range names {
				names[i] = strings.TrimSpace(name)
			}

			if len(names) > 0 {
				return &Ignore{Names: names}
			}

			return &Ignore{}
		}
	}

	return nil
}

func (i *Ignore) hasName(name string) bool {
	return slices.Contains(i.Names, name)
}

// ShouldIgnore reports whether the directive silences the named analyzer.
func (i *Ignore) ShouldIgnore(name string) bool {
	if len(i.Names) == 0 {
		return true
	}

	return i.hasName(name)
}

// ShouldIgnore reports whether the //iface:ignore directive of doc silences the named analyzer.
func ShouldIgnore(doc *ast.CommentGroup, name string) bool {
	dir := ParseIgnore(doc)
	if dir == nil {
		return false
	}

	return dir.ShouldIgnore(name)
}
