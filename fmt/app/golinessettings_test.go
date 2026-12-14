package app_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

const golinesSettingsGolden = "testdata/golinessettings.json"

const golinesSource = "package p\n\nimport \"fmt\"\n\ntype T struct {\n\tA    int    `json:\"a\" yaml:\"a\"`\n\tBbbb string `json:\"bbbb\" yaml:\"bbbb\"`\n}\n\n// F does nothing at all, and this comment is long enough to pass one hundred columns with ease, twice over.\nfunc F(a, b bool) {\n\tif a {\n\t\tif b {\n\t\t\tfmt.Println(\"aaaaaaaaaaaaaaaaaaaa\", \"bbbbbbbbbbbbbbbbbbbb\", \"cccccccccccccccccccc\", \"dd\")\n\t\t}\n\t}\n}\n\nvar X = fmt.Sprintf(\"%s %s\", \"aaaaaaaaaaaaaaaaaaaa\", \"bbbbbbbbbbbbbbbbbbbb\")\n\ntype B struct{}\n\nfunc (b B) Aaaaaaaaaaaaa() B { return b }\n\nfunc G(b B) B {\n\treturn b.Aaaaaaaaaaaaa().Aaaaaaaaaaaaa().Aaaaaaaaaaaaa().Aaaaaaaaaaaaa().Aaaaaaaaaaaaa().Aaaaaaaaaaaaa()\n}\n\nfunc H() string { return fmt.Sprint(B{}.Aaaaaaaaaaaaa(), \"a\") + fmt.Sprint(\"b\") }\n"

var golinesSettingKeys = []string{"max-len", "tab-len", "shorten-comments", "reformat-tags", "chain-split-dots"}

var golinesKinds = append([]gciKind{
	{"int-40", "40", "40", "40"},
	{"int-zero", "0", "0", "0"},
	{"int-one", "1", "1", "1"},
	{"int-eight", "8", "8", "8"},
	{"float-40", "40.0", "40.0", "40.0"},
	{"str-int", `"40"`, `"40"`, `"40"`},
	{"str-int-space", `" 40"`, `" 40"`, `" 40"`},
	{"str-int-plus", `"+40"`, `"+40"`, `"+40"`},
	{"str-int-hex", `"0x28"`, `"0x28"`, `"0x28"`},
	{"str-int-octal", `"050"`, `"050"`, `"050"`},
	{"str-int-underscore", `"1_0"`, `"1_0"`, `"1_0"`},
	{"str-float", `"40.5"`, `"40.5"`, `"40.5"`},
	{"str-true", `"true"`, `"true"`, `"true"`},
	{"str-false", `"false"`, `"false"`, `"false"`},
	{"str-one", `"1"`, `"1"`, `"1"`},
	{"str-zero", `"0"`, `"0"`, `"0"`},
	{"str-t", `"T"`, `"T"`, `"T"`},
	{"str-yes", `"yes"`, `"yes"`, `"yes"`},
	{"yaml-yes", "yes", "", ""},
	{"yaml-off", "off", "", ""},
	{"list-int", "[40]", "[40]", "[40]"},
	{"list-bool", "[true]", "[true]", "[true]"},
}, gciKinds...)

func golinesConfig(format string, keys map[string]string, settings [][2]string) string {
	k := func(s string) string {
		if v, ok := keys[s]; ok {
			return v
		}
		return s
	}
	var b strings.Builder
	switch format {
	case "yml":
		fmt.Fprintf(&b, "%s: \"2\"\nanchors: [&str prefix(example.com), &map {a: b}, &nullmap {a: null}]\n%s:\n  %s: [golines]\n  %s:\n    %s:\n", k("version"), k("formatters"), k("enable"), k("settings"), k("golines"))
		for _, s := range settings {
			fmt.Fprintf(&b, "      %s: %s\n", k(s[0]), s[1])
		}
	case "toml":
		fmt.Fprintf(&b, "%s = \"2\"\n\n[%s]\n%s = [\"golines\"]\n\n[%s.%s.%s]\n", k("version"), k("formatters"), k("enable"), k("formatters"), k("settings"), k("golines"))
		for _, s := range settings {
			fmt.Fprintf(&b, "%s = %s\n", k(s[0]), s[1])
		}
	default:
		var items []string
		for _, s := range settings {
			items = append(items, fmt.Sprintf("%q: %s", k(s[0]), s[1]))
		}
		fmt.Fprintf(&b, "{\"%s\": \"2\", \"%s\": {\"%s\": [\"golines\"], \"%s\": {\"%s\": {%s}}}}\n", k("version"), k("formatters"), k("enable"), k("settings"), k("golines"), strings.Join(items, ", "))
	}
	return b.String()
}

func golinesSettingsFixtures() []gciFixture {
	var out []gciFixture
	for _, format := range []string{"yml", "toml", "json"} {
		file := ".golangci." + format
		for _, key := range golinesSettingKeys {
			for _, kind := range golinesKinds {
				lit := kind.literal(format)
				if lit == "" {
					continue
				}
				out = append(out, gciFixture{Name: format + "." + key + "." + kind.name, config: golinesConfig(format, nil, [][2]string{{key, lit}}), file: file, source: golinesSource})
			}
		}
		all := [][2]string{{"max-len", "40"}, {"tab-len", "8"}, {"shorten-comments", "true"}, {"reformat-tags", "false"}, {"chain-split-dots", "false"}}
		out = append(out, gciFixture{Name: format + ".all", config: golinesConfig(format, nil, all), file: file, source: golinesSource})
		out = append(out, gciFixture{Name: format + ".none", config: golinesConfig(format, nil, nil), file: file, source: golinesSource})
		for _, key := range append([]string{"version", "formatters", "enable", "settings", "golines"}, golinesSettingKeys...) {
			for _, spelling := range []string{strings.ToUpper(key), titleCase(key)} {
				cfg := golinesConfig(format, map[string]string{key: spelling}, all)
				out = append(out, gciFixture{Name: format + ".key-" + spelling, config: cfg, file: file, source: golinesSource})
			}
		}
	}
	out = append(out, golinesEngineFixtures()...)
	return append(out, golinesTagFixtures()...)
}

const golinesCommentAfterChain = "package p\n\nimport \"net/http\"\n\nfunc F(w http.ResponseWriter) {\n\tw.Header().Set(\"Content-Type\", \"text/plain; charset=utf-8\") // normal header\n\tw.WriteHeader(http.StatusOK)\n\n\tw.Header().Set(\"AtEnd3\", \"value 3\")\n\n\t// These will appear\n\tw.WriteHeader(1)\n}\n"

func golinesEngineFixtures() []gciFixture {
	var out []gciFixture
	for _, src := range []struct{ name, src string }{{"settings-source", golinesSource}, {"comment-after-chain", golinesCommentAfterChain}} {
		for _, maxLen := range []string{"20", "40", "60", "80"} {
			for _, tabLen := range []string{"2", "4", "8"} {
				for _, flags := range []string{"tt", "tf", "ft", "ff"} {
					settings := [][2]string{{"max-len", maxLen}, {"tab-len", tabLen}, {"shorten-comments", map[byte]string{'t': "true", 'f': "false"}[flags[0]]}, {"chain-split-dots", map[byte]string{'t': "true", 'f': "false"}[flags[1]]}}
					name := fmt.Sprintf("engine.%s.max%s-tab%s-%s", src.name, maxLen, tabLen, flags)
					out = append(out, gciFixture{Name: name, config: golinesConfig("yml", nil, settings), file: ".golangci.yml", source: src.src})
				}
			}
		}
	}
	return out
}

var (
	tagKeys   = []string{"json", "yaml", "a", "x-y", "k_1", "é", "A.B", "a/b", "K!", "1", "j\x7f", "json", "yaml"}
	tagValues = []string{"v", "a b", `\"`, `\\`, `\n`, `\t`, `\x41`, `\u00e9`, `\101`, `\q`, `\'`, "'", "", "a,omitempty", "é", `\xff`, `\U0001F600`, `\a`, "日本"}
	tagSeps   = []string{" ", " ", " ", "", "  ", "\t", " \t"}
	tagJunk   = []string{":", `"`, `\`, "x", " :\"v\"", "k:", "k:v", "k:\"v"}
)

func golinesTagFixtures() []gciFixture {
	r := rand.New(rand.NewPCG(1381, 1))
	tag := func() string {
		var b strings.Builder
		if r.IntN(5) == 0 {
			b.WriteString(tagSeps[r.IntN(len(tagSeps))])
		}
		for j := range 1 + r.IntN(4) {
			if j > 0 {
				b.WriteString(tagSeps[r.IntN(len(tagSeps))])
			}
			fmt.Fprintf(&b, "%s:\"%s\"", tagKeys[r.IntN(len(tagKeys))], tagValues[r.IntN(len(tagValues))])
		}
		if r.IntN(8) == 0 {
			b.WriteString(tagJunk[r.IntN(len(tagJunk))])
		}
		if r.IntN(5) == 0 {
			b.WriteString(tagSeps[r.IntN(len(tagSeps))])
		}
		return b.String()
	}
	cfg := golinesConfig("yml", nil, nil)
	var out []gciFixture
	for i := range 300 {
		src := fmt.Sprintf("package p\n\ntype T struct {\n\tA int `json:\"a\" yaml:\"a\"`\n\tBbbb string `%s`\n\tC []*int `%s`\n\tD map[string]chan<- int `%s`\n\t*T `%s`\n}\n", tag(), tag(), tag(), tag())
		out = append(out, gciFixture{Name: fmt.Sprintf("tags.%03d", i), config: cfg, file: ".golangci.yml", source: src})
	}
	return out
}

func TestGolinesSettingsMatchGolangciLint(t *testing.T) {
	fixtures := golinesSettingsFixtures()
	if *recordPeer {
		recordPeerGolden(t, fixtures, golinesSettingsGolden, "golangci-lint 2.15.0 fmt")
	}
	matchPeerGolden(t, fixtures, golinesSettingsGolden, "TestGolinesSettingsMatchGolangciLint")
}

const golinesBlockGolden = "testdata/golinesblock.json"

func golinesBlockFixtures() []gciFixture {
	var out []gciFixture
	for _, format := range []string{"yml", "toml", "json"} {
		file := ".golangci." + format
		for _, kind := range golinesKinds {
			lit := kind.literal(format)
			if lit == "" {
				continue
			}
			var cfg string
			switch format {
			case "yml":
				cfg = "version: \"2\"\nanchors: [&str prefix(example.com), &map {a: b}, &nullmap {a: null}]\nformatters:\n  enable: [golines]\n  settings:\n    golines: " + lit + "\n"
			case "toml":
				cfg = "version = \"2\"\n\n[formatters]\nenable = [\"golines\"]\n\n[formatters.settings]\ngolines = " + lit + "\n"
			default:
				cfg = "{\"version\": \"2\", \"formatters\": {\"enable\": [\"golines\"], \"settings\": {\"golines\": " + lit + "}}}\n"
			}
			out = append(out, gciFixture{Name: format + ".block." + kind.name, config: cfg, file: file, source: golinesSource})
		}
	}
	return out
}

func TestGolinesBlockKindsMatchGolangciLint(t *testing.T) {
	fixtures := golinesBlockFixtures()
	if *recordPeer {
		recordPeerGolden(t, fixtures, golinesBlockGolden, "golangci-lint 2.15.0 fmt")
	}
	matchPeerGolden(t, fixtures, golinesBlockGolden, "TestGolinesBlockKindsMatchGolangciLint")
}
