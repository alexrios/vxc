package rules

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/lint"
	"github.com/versatile-sh/vxc/lint/typed/native/revive/internal/typeparams"
)

type disabledChecks struct {
	Const            bool
	Function         bool
	Method           bool
	PrivateReceivers bool
	PublicInterfaces bool
	RepetitiveNames  bool
	Type             bool
	Var              bool
}

const (
	checkNamePrivateReceivers = "privateReceivers"
	checkNamePublicInterfaces = "publicInterfaces"
	checkNameStuttering       = "stuttering"
)

func (dc *disabledChecks) isDisabled(checkName string) bool {
	switch checkName {
	case "var":
		return dc.Var
	case "const":
		return dc.Const
	case "function":
		return dc.Function
	case "method":
		return dc.Method
	case checkNamePrivateReceivers:
		return dc.PrivateReceivers
	case checkNamePublicInterfaces:
		return dc.PublicInterfaces
	case checkNameStuttering:
		return dc.RepetitiveNames
	case "type":
		return dc.Type
	default:
		return false
	}
}

var commonMethods = sync.OnceValue(func() map[string]bool {
	return map[string]bool{
		"Error":     true,
		"Read":      true,
		"ServeHTTP": true,
		"String":    true,
		"Write":     true,
		"Unwrap":    true,
	}
})

// ExportedRule lints naming and commenting conventions on exported symbols.
type ExportedRule struct {
	isRepetitiveMsg string
	disabledChecks  disabledChecks
}

var _ lint.ConfigurableRule = (*ExportedRule)(nil)

// Configure validates the rule configuration, and configures the rule accordingly.
func (r *ExportedRule) Configure(arguments lint.Arguments) error {
	r.disabledChecks = disabledChecks{PrivateReceivers: true, PublicInterfaces: true}
	r.isRepetitiveMsg = "stutters"
	for _, flag := range arguments {
		switch flag := flag.(type) {
		case string:
			switch {
			case isRuleOption(flag, "checkPrivateReceivers"):
				r.disabledChecks.PrivateReceivers = false
			case isRuleOption(flag, "disableStutteringCheck"):
				r.disabledChecks.RepetitiveNames = true
			case isRuleOption(flag, "sayRepetitiveInsteadOfStutters"):
				r.isRepetitiveMsg = "is repetitive"
			case isRuleOption(flag, "checkPublicInterface"):
				r.disabledChecks.PublicInterfaces = false
			case isRuleOption(flag, "disableChecksOnConstants"):
				r.disabledChecks.Const = true
			case isRuleOption(flag, "disableChecksOnFunctions"):
				r.disabledChecks.Function = true
			case isRuleOption(flag, "disableChecksOnMethods"):
				r.disabledChecks.Method = true
			case isRuleOption(flag, "disableChecksOnTypes"):
				r.disabledChecks.Type = true
			case isRuleOption(flag, "disableChecksOnVariables"):
				r.disabledChecks.Var = true
			default:
				return fmt.Errorf("unknown configuration flag %s for %s rule", flag, r.Name())
			}
		default:
			return fmt.Errorf("invalid argument for the %s rule: expecting a string, got %T", r.Name(), flag)
		}
	}

	return nil
}

// Apply applies the rule to given file.
func (r *ExportedRule) Apply(file *lint.File, args lint.Arguments) []lint.Failure {
	return lint.RunVisitor(file, r, args)
}

// NewVisitor creates a visitor that checks names and doc comments only in importable files.
func (r *ExportedRule) NewVisitor(file *lint.File, _ lint.Arguments) (ast.Visitor, func() []lint.Failure) {
	if !file.IsImportable() {
		return nil, nil
	}

	var failures []lint.Failure
	walker := lintExported{
		file: file,
		onFailure: func(failure lint.Failure) {
			failures = append(failures, failure)
		},
		genDeclMissingComments: map[*ast.GenDecl]bool{},
		isRepetitiveMsg:        r.isRepetitiveMsg,
		disabledChecks:         r.disabledChecks,
	}

	return &walker, func() []lint.Failure { return failures }
}

// Name returns the rule name.
func (*ExportedRule) Name() string {
	return "exported"
}

type lintExported struct {
	file                   *lint.File
	lastGenDecl            *ast.GenDecl
	genDeclMissingComments map[*ast.GenDecl]bool
	onFailure              func(lint.Failure)
	isRepetitiveMsg        string
	disabledChecks         disabledChecks
}

func (w *lintExported) lintFuncDoc(fn *ast.FuncDecl) {
	if !ast.IsExported(fn.Name.Name) {
		return
	}

	kind := "function"
	name := fn.Name.Name
	if isMethod := fn.Recv != nil && len(fn.Recv.List) > 0; isMethod {
		if !w.mustCheckMethod(fn) {
			return
		}

		kind = "method"
		recv := typeparams.ReceiverType(fn)
		name = recv + "." + name
	}

	if w.disabledChecks.isDisabled(kind) {
		return
	}

	status := w.checkGoDocStatus(fn.Doc, fn.Name.Name)
	switch status {
	case exportedGoDocStatusOK:
		return
	case exportedGoDocStatusMissing:
		w.addFailuref(fn, status.confidence(), lint.FailureCategoryComments,
			"exported %s %s should have comment or be unexported", kind, name,
		)
		return
	}

	firstCommentLine := w.firstCommentLine(fn.Doc)
	w.addFailuref(fn.Doc, status.confidence(), lint.FailureCategoryComments,
		`comment on exported %s %s should be of the form "%s ..."%s`, kind, name, fn.Name.Name, status.correctionHint(firstCommentLine),
	)
}

func (*lintExported) hasPrefixInsensitive(s, prefix string) bool {
	return strings.HasPrefix(strings.ToLower(s), strings.ToLower(prefix))
}

func (*lintExported) stripFirstRune(s string) string {

	firstRune, size := utf8.DecodeRuneInString(s)
	if firstRune == utf8.RuneError {
		return s
	}

	return s[size:]
}

func (w *lintExported) checkRepetitiveNames(id *ast.Ident, thing string) {
	if w.disabledChecks.RepetitiveNames {
		return
	}

	pkg, name := w.file.AST.Name.Name, id.Name
	if !ast.IsExported(name) {

		return
	}

	if len(name) <= len(pkg) {

		return
	}
	if !strings.EqualFold(pkg, name[:len(pkg)]) {
		return
	}

	rem := name[len(pkg):]
	if next, _ := utf8.DecodeRuneInString(rem); next == '_' || unicode.IsUpper(next) {
		w.addFailuref(id, 0.8, lint.FailureCategoryNaming,
			"%s name will be used as %s.%s by other packages, and that %s; consider calling this %s", thing, pkg, name, w.isRepetitiveMsg, rem,
		)
	}
}

var articles = sync.OnceValue(func() []string { return []string{"A", "An", "The", "This"} })

func (w *lintExported) lintTypeDoc(t *ast.TypeSpec, doc *ast.CommentGroup, firstCommentLine string) {
	if w.disabledChecks.isDisabled("type") {
		return
	}

	typeName := t.Name.Name

	if !ast.IsExported(typeName) {
		return
	}

	if firstCommentLine == "" {
		w.addFailuref(t, 1, lint.FailureCategoryComments,
			"exported type %v should have comment or be unexported", t.Name,
		)
		return
	}

	expectedPrefix := typeName
	for _, a := range articles() {
		if typeName == a {
			continue
		}
		var found bool
		if firstCommentLine, found = strings.CutPrefix(firstCommentLine, a+" "); found {
			expectedPrefix = a + " " + typeName
			break
		}
	}

	status := w.checkGoDocStatus(doc, expectedPrefix)
	if status == exportedGoDocStatusOK {
		return
	}
	w.addFailuref(doc, status.confidence(), lint.FailureCategoryComments,
		`comment on exported type %v should be of the form "%s ..." (with optional leading article)%s`, t.Name, typeName, status.correctionHint(firstCommentLine),
	)
}

func (w *lintExported) checkValueNames(names []*ast.Ident, nodeToBlame ast.Node, kind string) bool {

	if len(names) < 2 {
		return true
	}

	for _, n := range names[1:] {
		if ast.IsExported(n.Name) {
			w.addFailuref(nodeToBlame, 1, lint.FailureCategoryComments,
				"exported %s %s should have its own declaration", kind, n.Name,
			)
			return false
		}
	}

	return true
}

func (w *lintExported) lintValueSpecDoc(vs *ast.ValueSpec, gd *ast.GenDecl, genDeclMissingComments map[*ast.GenDecl]bool) {
	kind := "var"
	if gd.Tok == token.CONST {
		kind = "const"
	}

	if w.disabledChecks.isDisabled(kind) {
		return
	}

	if !w.checkValueNames(vs.Names, vs, kind) {
		return
	}

	name := vs.Names[0].Name
	if !ast.IsExported(name) {
		return
	}

	vsFirstCommentLine := w.firstCommentLine(vs.Doc)
	gdFirstCommentLine := w.firstCommentLine(gd.Doc)
	if vsFirstCommentLine == "" && gdFirstCommentLine == "" {
		if genDeclMissingComments[gd] {
			return
		}
		block := ""
		if kind == "const" && gd.Lparen.IsValid() {
			block = " (or a comment on this block)"
		}
		w.addFailuref(vs, 1, lint.FailureCategoryComments,
			"exported %s %s should have comment%s or be unexported", kind, name, block,
		)
		genDeclMissingComments[gd] = true
		return
	}

	if gdFirstCommentLine != "" && gd.Lparen.IsValid() {
		return
	}

	var doc *ast.CommentGroup
	switch {
	case vsFirstCommentLine != "":
		doc = vs.Doc
	case vsFirstCommentLine != "" && gdFirstCommentLine == "":
		doc = vs.Comment
	default:
		doc = gd.Doc
	}
	firstCommentLine := w.firstCommentLine(doc)

	status := w.checkGoDocStatus(doc, name)
	if status == exportedGoDocStatusOK {
		return
	}
	w.addFailuref(doc, status.confidence(), lint.FailureCategoryComments,
		`comment on exported %s %s should be of the form "%s ..."%s`, kind, name, name, status.correctionHint(firstCommentLine),
	)
}

type exportedGoDocStatus int

const (
	exportedGoDocStatusOK exportedGoDocStatus = iota
	exportedGoDocStatusMissing
	exportedGoDocStatusCaseMismatch
	exportedGoDocStatusFirstLetterMismatch
	exportedGoDocStatusUnexpected
)

func (gds exportedGoDocStatus) confidence() float64 {
	if gds == exportedGoDocStatusUnexpected {
		return 0.8
	}
	return 1
}

func (gds exportedGoDocStatus) correctionHint(firstCommentLine string) string {
	firstWord, _, _ := strings.Cut(firstCommentLine, " ")
	switch gds {
	case exportedGoDocStatusCaseMismatch:
		return ` by using its correct casing, not "` + firstWord + ` ..."`
	case exportedGoDocStatusFirstLetterMismatch:
		return ` to match its exported status, not "` + firstWord + ` ..."`
	}

	return ""
}

func (w *lintExported) checkGoDocStatus(comment *ast.CommentGroup, name string) exportedGoDocStatus {
	firstCommentLine := w.firstCommentLine(comment)
	if firstCommentLine == "" {
		return exportedGoDocStatusMissing
	}

	name = strings.TrimSpace(name)

	expectedPrefix := name + " "
	if strings.HasPrefix(firstCommentLine, expectedPrefix) {
		return exportedGoDocStatusOK
	}

	if !w.hasPrefixInsensitive(firstCommentLine, expectedPrefix) {
		return exportedGoDocStatusUnexpected
	}

	if strings.HasPrefix(w.stripFirstRune(firstCommentLine), w.stripFirstRune(expectedPrefix)) {

		return exportedGoDocStatusFirstLetterMismatch
	}

	return exportedGoDocStatusCaseMismatch
}

func (*lintExported) firstCommentLine(comment *ast.CommentGroup) (result string) {
	if comment == nil {
		return ""
	}

	commentWithoutDirectives := comment.Text()
	for line := range strings.SplitSeq(commentWithoutDirectives, "\n") {
		line := strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "Deprecated: ") {
			break
		}

		result = line
		break
	}

	return result
}

func (w *lintExported) Visit(n ast.Node) ast.Visitor {
	switch v := n.(type) {
	case *ast.GenDecl:
		switch v.Tok {
		case token.IMPORT:
			return nil
		case token.CONST, token.TYPE, token.VAR:
			w.lastGenDecl = v
		}
		return w
	case *ast.FuncDecl:
		w.lintFuncDoc(v)
		if v.Recv == nil {

			w.checkRepetitiveNames(v.Name, "func")
		}

		return nil
	case *ast.TypeSpec:

		doc := v.Doc

		fcl := w.firstCommentLine(doc)
		if fcl == "" {
			doc = w.lastGenDecl.Doc
			fcl = w.firstCommentLine(doc)
		}
		w.lintTypeDoc(v, doc, fcl)
		w.checkRepetitiveNames(v.Name, "type")

		if !w.disabledChecks.PublicInterfaces {
			if iface, ok := v.Type.(*ast.InterfaceType); ok {
				if ast.IsExported(v.Name.Name) {
					w.doCheckPublicInterface(v.Name.Name, iface)
				}
			}
		}

		return nil
	case *ast.ValueSpec:
		w.lintValueSpecDoc(v, w.lastGenDecl, w.genDeclMissingComments)
		return nil
	}
	return w
}

func (w *lintExported) doCheckPublicInterface(typeName string, iface *ast.InterfaceType) {
	for _, m := range iface.Methods.List {
		w.lintInterfaceMethod(typeName, m)
	}
}

func (w *lintExported) lintInterfaceMethod(typeName string, m *ast.Field) {
	if len(m.Names) == 0 {
		return
	}
	if !ast.IsExported(m.Names[0].Name) {
		return
	}

	name := m.Names[0].Name
	status := w.checkGoDocStatus(m.Doc, name)
	switch status {
	case exportedGoDocStatusOK:
		return
	case exportedGoDocStatusMissing:
		w.addFailuref(m, status.confidence(), lint.FailureCategoryComments,
			"public interface method %s.%s should be commented", typeName, name,
		)
		return
	}

	firstCommentLine := w.firstCommentLine(m.Doc)
	w.addFailuref(m.Doc, status.confidence(), lint.FailureCategoryComments,
		`comment on exported interface method %s.%s should be of the form "%s ..."%s`, typeName, name, name, status.correctionHint(firstCommentLine),
	)
}

func (w *lintExported) mustCheckMethod(fn *ast.FuncDecl) bool {
	recv := typeparams.ReceiverType(fn)

	if !ast.IsExported(recv) && w.disabledChecks.PrivateReceivers {
		return false
	}

	name := fn.Name.Name
	if commonMethods()[name] {
		return false
	}

	switch name {
	case "Len", "Less", "Swap":
		sortables := w.file.Pkg.Sortable()
		if sortables[recv] {
			return false
		}
	}

	return true
}

func (w *lintExported) addFailuref(node ast.Node, confidence float64, category lint.FailureCategory, message string, args ...any) {
	w.onFailure(lint.Failure{
		Node:       node,
		Confidence: confidence,
		Category:   category,
		Failure:    fmt.Sprintf(message, args...),
	})
}
