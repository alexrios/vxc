// Package analysisutil holds helpers shared by the testifylint checkers.
package analysisutil

import "strings"

var whitespaceRemover = strings.NewReplacer("\n", "", "\\n", "", "\t", "", "\\t", "", " ", "")

// IsJSONLike reports whether the text resembles JSON with object keys and values.
func IsJSONLike(s string) bool {
	s = whitespaceRemover.Replace(unescape(s))

	var startMatch bool
	for _, prefix := range []string{
		`{{`, `{[`, `{"`,
		`[{{`, `[{[`, `[{"`,
	} {
		if strings.HasPrefix(s, prefix) {
			startMatch = true
			break
		}
	}
	if !startMatch {
		return false
	}

	for _, keyValue := range []string{`":{`, `":[`, `":"`} {
		if strings.Contains(s, keyValue) {
			return true
		}
	}
	return false

}

func unescape(s string) string {
	s = strings.ReplaceAll(s, `\"`, `"`)
	s = unquote(s, `"`)
	s = unquote(s, "`")
	return s
}

func unquote(s string, q string) string {
	return strings.TrimLeft(strings.TrimRight(s, q), q)
}
