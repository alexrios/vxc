package format_test

import (
	"context"
	"go/build"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/vxc/fmt/format"
	"github.com/versatile-sh/vxc/fmt/gomod"
)

func swaggoPipeline(t *testing.T, exact bool, prefix string) (*format.Pipeline, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	proj, err := gomod.Load(gomod.Env{GOROOT: build.Default.GOROOT, GOOS: build.Default.GOOS, GOARCH: build.Default.GOARCH}, dir)
	if err != nil {
		t.Fatal(err)
	}
	return &format.Pipeline{Swaggo: &format.Swaggo{LocalPrefix: prefix}, Project: proj, Source: &gomod.Source{Project: proj, Index: &gomod.Index{}}, TokenCheck: true, Exact: exact}, dir
}

func TestSwaggoMatchesGolangciLint(t *testing.T) {
	cases := []struct{ name, file, in, want string }{
		{"main", "main.go", "package main\n\t// @title Swagger Example API\n\t// @version 1.0\n\t// @description This is a sample server Petstore server.\n\t// @termsOfService http://swagger.io/terms/\n\n\t// @contact.name API Support\n\t// @contact.url http://www.swagger.io/support\n\n\t// @securityDefinitions.apikey ApiKeyAuth\n\t// @in header\n\t// @name Authorization\n\tfunc main() {}",
			"package main\n\n//\t@title\t\t\tSwagger Example API\n//\t@version\t\t1.0\n//\t@description\tThis is a sample server Petstore server.\n//\t@termsOfService\thttp://swagger.io/terms/\n\n//\t@contact.name\tAPI Support\n//\t@contact.url\thttp://www.swagger.io/support\n\n// @securityDefinitions.apikey\tApiKeyAuth\n// @in\t\t\t\t\t\t\theader\n// @name\t\t\t\t\t\tAuthorization\nfunc main() {}\n"},
		{"two functions", "main.go", "package main\n\n// @Produce json\n// @Success 200 {object} string\n// @Failure 400 {object} string\n\tfunc A() {}\n\n// @Description Description of B.\n// @Produce json\n// @Success 200 {array} string\n// @Failure 400 {object} string\n\tfunc B() {}",
			"package main\n\n// @Produce\tjson\n// @Success\t200\t{object}\tstring\n// @Failure\t400\t{object}\tstring\nfunc A() {}\n\n// @Description\tDescription of B.\n// @Produce\t\tjson\n// @Success\t\t200\t{array}\t\tstring\n// @Failure\t\t400\t{object}\tstring\nfunc B() {}\n"},
		{"api", "api.go", "package api\n\nimport \"net/http\"\n\n// @Summary Add a new pet to the store\n// @Description get string by ID\n// @ID get-string-by-int\n// @Accept  json\n// @Produce  json\n// @Param   some_id      path   int     true  \"Some ID\" Format(int64)\n// @Param   some_id      body web.Pet true  \"Some ID\"\n// @Success 200 {string} string\t\"ok\"\n// @Failure 400 {object} web.APIError \"We need ID!!\"\n// @Failure 404 {object} web.APIError \"Can not find ID\"\n// @Router /testapi/get-string-by-int/{some_id} [get]\n\tfunc GetStringByInt(w http.ResponseWriter, r *http.Request) {}",
			"package api\n\nimport \"net/http\"\n\n// @Summary\t\tAdd a new pet to the store\n// @Description\tget string by ID\n// @ID\t\t\t\tget-string-by-int\n// @Accept\t\t\tjson\n// @Produce\t\tjson\n// @Param\t\t\tsome_id\tpath\t\tint\t\t\t\ttrue\t\"Some ID\"\tFormat(int64)\n// @Param\t\t\tsome_id\tbody\t\tweb.Pet\t\t\ttrue\t\"Some ID\"\n// @Success\t\t200\t\t{string}\tstring\t\t\t\"ok\"\n// @Failure\t\t400\t\t{object}\tweb.APIError\t\"We need ID!!\"\n// @Failure\t\t404\t\t{object}\tweb.APIError\t\"Can not find ID\"\n// @Router\t\t\t/testapi/get-string-by-int/{some_id} [get]\nfunc GetStringByInt(w http.ResponseWriter, r *http.Request) {}\n"},
		{"non swag comment", "non_swag.go", "package api\n\n// @Summary Add a new pet to the store\n// @Description get string by ID\n// @ID get-string-by-int\n// @ Accept json\n// This is not a @swag comment",
			"package api\n\n//\t@Summary\t\tAdd a new pet to the store\n//\t@Description\tget string by ID\n//\t@ID\t\t\t\tget-string-by-int\n// @ Accept json\n// This is not a @swag comment\n"},
		{"empty body", "empty.go", "package empty\n\n// @Summary Add a new pet to the store\n// @Description  ",
			"package empty\n\n//\t@Summary\tAdd a new pet to the store\n//\t@Description\n"},
		{"align attribute", "align.go", "package align\n\n// @Summary Add a new pet to the store\n//  @Description Description",
			"package align\n\n//\t@Summary\t\tAdd a new pet to the store\n//\t@Description\tDescription\n"},
		{"unused import", "u.go", "package m\n\nimport \"strings\"\n\n// Get godoc\n// @Summary   Get\nfunc Get() {}\n",
			"package m\n\n// Get godoc\n//\n//\t@Summary\tGet\nfunc Get() {}\n"},
		{"missing import", "m.go", "package m\n\n// Get godoc\n// @Summary   Get\nfunc Get() string { return strings.ToUpper(\"x\") }\n",
			"package m\n\nimport \"strings\"\n\n// Get godoc\n//\n//\t@Summary\tGet\nfunc Get() string { return strings.ToUpper(\"x\") }\n"},
		{"unchanged", "c.go", "package m\n\nfunc Get() {}\n", "package m\n\nfunc Get() {}\n"},
	}
	for _, tc := range cases {
		for _, exact := range []bool{false, true} {
			t.Run(tc.name, func(t *testing.T) {
				p, dir := swaggoPipeline(t, exact, "")
				in := []byte(tc.in)
				res, err := p.File(context.Background(), filepath.Join(dir, tc.file), in, false, false)
				if err != nil {
					t.Fatalf("exact=%v: %v", exact, err)
				}
				if string(res.Out) != tc.want {
					t.Fatalf("exact=%v:\ngot  %q\nwant %q", exact, res.Out, tc.want)
				}
				if string(in) != tc.in {
					t.Fatalf("exact=%v: the input was modified", exact)
				}
			})
		}
	}
}

func TestSwaggoReportsASyntaxError(t *testing.T) {
	p, dir := swaggoPipeline(t, false, "")
	if _, err := p.File(context.Background(), filepath.Join(dir, "invalid.go"), []byte("package invalid\n\tfunc invalid() {"), false, false); err == nil {
		t.Fatal("a file that does not parse formatted without an error")
	}
}

func TestSwaggoWarnsAndKeepsTheTextOnASyntaxError(t *testing.T) {
	p, dir := swaggoPipeline(t, false, "")
	p.Warn = true
	src := "package invalid\n\n// @Summary   x\nfunc invalid( {\n"
	res, err := p.File(context.Background(), filepath.Join(dir, "invalid.go"), []byte(src), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Out) != src || len(res.Warnings) != 1 {
		t.Fatalf("got %q with warnings %q", res.Out, res.Warnings)
	}
}
