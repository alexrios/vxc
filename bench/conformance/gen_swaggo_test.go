package conformance

import "strings"

func swaggoCase(name, category, summary, src string, extra ...string) gen {
	return gen{name: "swaggo/" + name, tool: "vxfmt", peers: "swaggo", category: category, tags: "vxfmt swaggo", summary: summary,
		files: append([]string{"go.mod", gomod("example.com/m"), "a.go", src}, extra...)}
}

func swagFunc(doc string) string {
	return "package m\n\nimport \"net/http\"\n\n" + doc + "func Handler(w http.ResponseWriter, r *http.Request) {}\n"
}

func swaggoScenarios() []gen {
	var out []gen
	for _, s := range []struct{ name, category, summary, doc string }{
		{"param-spaces", Finding, "spaces between the fields of an @Param become tabs", "// Get godoc\n// @Param   id   path  int  true  \"User ID\"\n// @Router /users/{id} [get]\n"},
		{"param-tabs", Finding, "tabs between the fields of an @Param are kept as tabs and aligned", "// Get godoc\n// @Param\tid\tpath\tint\ttrue\t\"User ID\"\n// @Router /users/{id} [get]\n"},
		{"mixed-whitespace", Finding, "a mix of tabs and spaces collapses to one tab per gap", "// Get godoc\n// @Param \t id \t path int true \"User ID\"\n// @Router /x [get]\n"},
		{"aligned-columns", Finding, "attributes of one block are aligned to a common column", "// Get godoc\n// @Summary Get a user\n// @Description Gets the user by id\n// @Tags users\n// @Accept json\n// @Produce json\n// @Param id path int true \"User ID\"\n// @Success 200 {object} User\n// @Failure 404 {string} string \"not found\"\n// @Router /users/{id} [get]\n"},
		{"summary-body-untouched", Finding, "the body of @Summary and @Description keeps its inner spaces", "// Get godoc\n// @Summary   Get   a   user\n// @Description  Gets   the  user\n"},
		{"success", Finding, "@Success splits code, type and quoted description", "// Get godoc\n// @Success   200   {object}   User   \"the user\"\n"},
		{"failure", Finding, "@Failure splits like @Success", "// Get godoc\n// @Failure  400  {object}  Err  \"bad  request\"\n"},
		{"response", Finding, "@Response splits like @Success", "// Get godoc\n// @Response  200  {string}  string  \"ok\"\n"},
		{"header", Finding, "@Header splits its fields", "// Get godoc\n// @Header  200  {string}  Token  \"token\"\n"},
		{"mixed-case-attr", Finding, "the attribute name is matched without case", "// Get godoc\n// @PARAM   id   path  int  true  \"User ID\"\n// @param  name  query  string  false  \"Name\"\n"},
		{"quoted-spaces", Finding, "spaces inside a quoted description are kept", "// Get godoc\n// @Param   q   query   string   false   \"a  quoted   description  with   spaces\"\n"},
		{"unbalanced-quote", Finding, "an unterminated quote keeps the rest of the line", "// Get godoc\n// @Param   q   query   string   false   \"unterminated   quote\n"},
		{"braces", Finding, "spaces inside braces are kept", "// Get godoc\n// @Success   200   {object}   Response{data=[]User}   \"ok\"\n// @Success   201   {object}   Response{data=map[string]  int}   \"ok\"\n"},
		{"brackets", Finding, "spaces inside brackets are kept", "// Get godoc\n// @Param   ids   query   []int  true   \"IDs\"\n// @Param   m   body   map[string][  ]int  true   \"M\"\n"},
		{"parentheses", Finding, "spaces inside parentheses are kept", "// Get godoc\n// @Param   a   query   string   false   \"A\"   Enums(a,  b,  c)\n"},
		{"nested-braces", Finding, "nested braces are matched by depth", "// Get godoc\n// @Success   200   {object}   Response{data=Page{items=[]  User}}   \"ok\"\n"},
		{"attribute-only", Finding, "an attribute with no body is aligned with its neighbours", "// Get godoc\n// @Deprecated\n// @Summary    Get\n"},
		{"dotted-attribute", Finding, "an attribute with a dot is one attribute", "// Package m godoc\n// @contact.name   API  Support\n// @license.name Apache 2.0\n// @securityDefinitions.apikey   ApiKeyAuth\n// @in header\n"},
		{"two-spaces-after-slashes", Finding, "extra spaces between // and the attribute are removed", "// Get godoc\n//   @Summary   Get\n//     @Router  /x [get]\n"},
		{"tab-after-slashes", Finding, "a tab between // and the attribute counts as the gap", "// Get godoc\n//\t@Summary Get\n//\t@Router /x [get]\n"},
		{"no-space-after-slashes", Finding, "//@Summary without a space is not an attribute line, but the imports pass prints it as // @Summary, which the next run aligns", "//@Summary   Get\n//@Param   id   path  int  true  \"x\"\n"},
		{"block-comment", Success, "a block comment is not an attribute line", "/* @Param   id   path  int  true  \"x\" */\n"},
		{"inline-trailing", Edge, "a trailing comment on code is not aligned with the doc block", ""},
		{"non-annotation-between", Finding, "a plain line between annotations splits the alignment only inside the same group", "// Get godoc\n// @Summary  Get\n// plain text\n// @Param   id   path  int  true  \"x\"\n"},
		{"blank-comment-line", Finding, "an empty // line between annotations", "// Get godoc\n// @Summary  Get\n//\n// @Router  /x [get]\n"},
		{"long-then-short", Finding, "a long attribute pads the short ones", "// Get godoc\n// @Description   a   long   description   of   the   endpoint   in   many   words\n// @ID  x\n"},
		{"unicode-body", Finding, "multi-byte text in a body", "// Get godoc\n// @Summary   Obter   usuário\n// @Param   nome   query   string   false   \"Nome  do  usuário\"\n"},
		{"trailing-spaces", Finding, "trailing spaces after the body", "// Get godoc\n// @Summary Get   \n// @Router /x [get]   \n"},
		{"dash-attribute", Finding, "extension attributes", "// Get godoc\n// @x-codeSamples  file\n// @x-name  value\n"},
		{"email-like", Finding, "an @ inside the body is not an attribute", "// Get godoc\n// @contact.email   me@example.com\n// @Summary   mail  me@example.com\n"},
	} {
		src := swagFunc(s.doc)
		if s.name == "inline-trailing" {
			src = "package m\n\nvar X = 1 // @Param   id   path  int  true  \"x\"\n"
		}
		g := swaggoCase(s.name, s.category, s.summary, src)
		if s.name == "no-space-after-slashes" {
			g.tags += " " + unstablePeer
		}
		out = append(out, g)
	}
	for _, s := range []struct{ name, category, summary, src string }{
		{"already-formatted", Edge, "an annotated block the formatter already printed stays", swagFunc("// Get godoc\n// @Summary\tGet\n// @Router\t/x [get]\n")},
		{"two-functions", Finding, "each comment group aligns by itself", "package m\n\n// A godoc\n// @Summary  A\n// @Description  long   description\nfunc A() {}\n\n// B godoc\n// @Description  B\n// @ID  b\nfunc B() {}\n"},
		{"general-api-info", Finding, "the package-level API block", "// @title  Swagger   Example   API\n// @version  1.0\n// @description  This   is   a   sample   server.\n// @host  api.example.com\n// @BasePath  /api/v1\npackage m\n"},
		{"crlf", Edge, "carriage returns in the comment block", "package m\r\n\r\n// Get godoc\r\n// @Summary   Get\r\n// @Param   id   path  int  true  \"x\"\r\nfunc Get() {}\r\n"},
		{"no-final-newline", Edge, "a file with no final newline ending in an annotation", "package m\n\n// Get godoc\n// @Summary   Get\nfunc Get() {}\n// @Param   id   path  int  true  \"x\""},
		{"annotation-at-eof", Edge, "an annotation comment as the last line", "package m\n\nfunc Get() {}\n\n// @Summary   Get\n"},
		{"in-function-body", Finding, "annotations inside a function body are aligned too", "package m\n\nfunc Get() {\n\t// @Summary   Get\n\t// @Param   id   path  int  true  \"x\"\n\t_ = 1\n}\n"},
		{"in-struct", Finding, "annotations in a struct are aligned too", "package m\n\ntype T struct {\n\t// @Summary   x\n\t// @Param   id   path  int  true  \"x\"\n\tA int\n}\n"},
		{"indented-edit", Edge, "an indented annotation block keeps its indentation", "package m\n\nfunc Get() {\n\t// @Summary   Get\n\t// @Router  /x [get]\n}\n"},
		{"unused-import", Finding, "the imports pass removes an unused import after the alignment", "package m\n\nimport \"strings\"\n\n// Get godoc\n// @Summary   Get\nfunc Get() {}\n"},
		{"missing-import", Finding, "the imports pass adds a missing standard import", "package m\n\n// Get godoc\n// @Summary   Get\nfunc Get() string { return strings.ToUpper(\"x\") }\n"},
		{"unsorted-imports", Finding, "the imports pass sorts the imports", "package m\n\nimport (\n\t\"strings\"\n\t\"fmt\"\n)\n\n// Get godoc\n// @Summary   Get\nfunc Get() string { return fmt.Sprint(strings.ToUpper(\"x\")) }\n"},
		{"no-annotations-unused-import", Finding, "a file with no annotation still goes through the imports pass", "package m\n\nimport \"strings\"\n\nfunc Get() {}\n"},
		{"no-annotations-clean", Success, "a clean file with no annotation is unchanged", "package m\n\nfunc Get() {}\n"},
		{"not-gofmt-clean", Edge, "the stage is not gofmt: code formatting is left to the imports pass printer", "package m\n\nfunc Get( ) {\nx:=1\n_ = x\n}\n"},
		{"parse-error", Edge, "a file that does not parse keeps its text and logs a warning", "package m\n\n// @Summary   Get\nfunc Get( {\n"},
		{"no-package", Edge, "a file with no package clause", "// @Summary   Get\nvar X = 1\n"},
		{"generated-file", Edge, "vxfmt formats a generated file named on the command line, golangci-lint fmt leaves it", "// Code generated by x. DO NOT EDIT.\n\npackage m\n\n// @Summary   Get\nfunc Get() {}\n"},
		{"line-directive", Edge, "a //line directive before an annotation", "package m\n\n//line gen.y:10\n// @Summary   Get\nfunc Get() {}\n"},
		{"many-lines", Finding, "a block of twelve annotations", "package m\n\n// Get godoc\n" + strings.Repeat("// @Param   p   query  string  false  \"p\"\n", 12) + "func Get() {}\n"},
	} {
		g := swaggoCase(s.name, s.category, s.summary, s.src)
		if s.name == "no-final-newline" {
			g.noFinalNewline = "a.go"
		}
		if s.name == "generated-file" {
			g.diverge, g.class = "swaggo="+generatedLax, "vxfmt=findings swaggo=clean"
		}
		out = append(out, g)
	}
	for _, attr := range []string{"Param", "Success", "Failure", "Response", "Header"} {
		for _, tc := range []struct{ name, field string }{
			{"quoted", `"two  words"`},
			{"empty", `""`},
			{"nested", "Page{items=[]  User}"},
			{"list", "Enums(red,  blue)"},
			{"index", "map[  string]User"},
			{"unicode", `"página  中"`},
			{"open", "{object  User"},
			{"close", "object}  User"},
			{"tab", "\"one\ttwo\""},
			{"punctuation", `"name,  size: 10"`},
		} {
			doc := "// Handler godoc\n// @" + attr + "  200   " + tc.field + "   User\n// @Router /users [get]\n"
			src := strings.Replace(swagFunc(doc), "import \"net/http\"\n\n", "", 1)
			out = append(out, swaggoCase(strings.ToLower(attr)+"-"+tc.name+"-import", Finding, "@"+attr+" field ("+tc.name+") with a missing import", src))
		}
	}
	return out
}
