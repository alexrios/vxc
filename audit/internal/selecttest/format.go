package selecttest

import (
	"fmt"
	"strings"
)

// Format renders a selection as "list" (one package.Test per line) or "go-test" (one go test command per package).
func Format(r Result, kind string) (string, error) {
	switch kind {
	case "list":
		return formatList(r), nil
	case "go-test":
		return formatGoTest(r), nil
	}
	return "", fmt.Errorf("unknown format %q: want list or go-test", kind)
}

func formatList(r Result) string {
	var b strings.Builder
	for _, c := range r.Tests {
		fmt.Fprintf(&b, "%s.%s\n", c.Package, c.Name)
	}
	for _, pkg := range r.Fresh {
		fmt.Fprintf(&b, "%s\n", pkg)
	}
	return b.String()
}

func formatGoTest(r Result) string {
	var order []string
	names := map[string][]string{}
	for _, c := range r.Tests {
		if _, ok := names[c.Package]; !ok {
			order = append(order, c.Package)
		}
		names[c.Package] = append(names[c.Package], c.Name)
	}
	var b strings.Builder
	for _, pkg := range order {
		fmt.Fprintf(&b, "go test %s -run '^(%s)$'\n", pkg, strings.Join(names[pkg], "|"))
	}
	for _, pkg := range r.Fresh {
		fmt.Fprintf(&b, "go test %s\n", pkg)
	}
	return b.String()
}
