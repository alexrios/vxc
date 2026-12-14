package naming

import (
	"strings"
	"sync"
	"unicode"
)

var commonInitialisms = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"ACL":   true,
		"API":   true,
		"ASCII": true,
		"CPU":   true,
		"CSS":   true,
		"DNS":   true,
		"EOF":   true,
		"GUID":  true,
		"HTML":  true,
		"HTTP":  true,
		"HTTPS": true,
		"ID":    true,
		"IDS":   true,
		"IP":    true,
		"JSON":  true,
		"LHS":   true,
		"QPS":   true,
		"RAM":   true,
		"RHS":   true,
		"RPC":   true,
		"SLA":   true,
		"SMTP":  true,
		"SQL":   true,
		"SSH":   true,
		"TCP":   true,
		"TLS":   true,
		"TTL":   true,
		"UDP":   true,
		"UI":    true,
		"UID":   true,
		"UUID":  true,
		"URI":   true,
		"URL":   true,
		"UTF8":  true,
		"VM":    true,
		"XML":   true,
		"XMPP":  true,
		"XSRF":  true,
		"XSS":   true,
	}
})

// Name returns a different name of struct, var, const, or function if it should be different.
func Name(name string, allowlist, blocklist []string, skipInitialismNameChecks bool) (should string) {

	if name == "_" {
		return name
	}
	allLower := true
	for _, r := range name {
		if !unicode.IsLower(r) {
			allLower = false
			break
		}
	}
	if allLower {
		return name
	}

	runes := []rune(name)
	w, i := 0, 0
	for i+1 <= len(runes) {
		eow := false
		switch {
		case i+1 == len(runes):
			eow = true
		case runes[i+1] == '_':

			eow = true
			n := 1
			for i+n+1 < len(runes) && runes[i+n+1] == '_' {
				n++
			}

			if i+n+1 < len(runes) && unicode.IsDigit(runes[i]) && unicode.IsDigit(runes[i+n+1]) {
				n--
			}

			copy(runes[i+1:], runes[i+n+1:])
			runes = runes[:len(runes)-n]
		case unicode.IsLower(runes[i]) && !unicode.IsLower(runes[i+1]):

			eow = true
		}
		i++
		if !eow {
			continue
		}

		word := string(runes[w:i])
		ignoreInitWarnings := map[string]bool{}
		for _, i := range allowlist {
			ignoreInitWarnings[i] = true
		}

		extraInits := map[string]bool{}
		for _, i := range blocklist {
			extraInits[i] = true
		}

		if u := strings.ToUpper(word); !skipInitialismNameChecks && (commonInitialisms()[u] || extraInits[u]) && !ignoreInitWarnings[u] {

			if w == 0 && unicode.IsLower(runes[w]) {
				u = strings.ToLower(u)
			}

			if u == "IDS" {
				u = "IDs"
			}

			copy(runes[w:], []rune(u))
		} else if w > 0 && strings.ToLower(word) == word {

			runes[w] = unicode.ToUpper(runes[w])
		}
		w = i
	}
	return string(runes)
}
