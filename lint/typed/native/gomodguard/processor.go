package gomodguard

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
	"golang.org/x/mod/modfile"
)

const (
	blockReasonNotInAllowedList         = "import of package `%s` is blocked because the module is not in the allowed modules list."
	blockReasonInBlockedList            = "import of package `%s` is blocked because the module is in the blocked modules list."
	blockReasonHasLocalReplaceDirective = "import of package `%s` is blocked because the module has a local replace directive."
	blockReasonInvalidVersionConstraint = "import of package `%s` is blocked because the version constraint is invalid."
)

type issue struct {
	fileName   string
	lineNumber int
	position   token.Position
	reason     string
}

type allowed struct {
	modules []string
	domains []string
}

type blockedModule struct {
	recommendations []string
	reason          string
}

type blockedVersion struct {
	version string
	reason  string
}

type configuration struct {
	allowed                allowed
	blockedModules         []map[string]blockedModule
	blockedVersions        []map[string]blockedVersion
	localReplaceDirectives bool
}

type processor struct {
	config                    *configuration
	modfile                   *modfile.File
	blockedModulesFromModFile map[string][]string
}

func (p *processor) processFiles(filenames []string) (issues []issue) {
	for _, filename := range filenames {
		data, err := os.ReadFile(filepath.Clean(filename))
		if err != nil {
			issues = append(issues, issue{
				fileName: filename,
				reason:   fmt.Sprintf("unable to read file, file cannot be linted (%s)", err.Error()),
			})
			continue
		}
		issues = append(issues, p.process(filename, data)...)
	}
	return issues
}

func (p *processor) process(filename string, data []byte) (issues []issue) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, filename, data, parser.ParseComments)
	if err != nil {
		issues = append(issues, issue{
			fileName: filename,
			reason:   fmt.Sprintf("invalid syntax, file cannot be linted (%s)", err.Error()),
		})
		return
	}

	imports := file.Imports
	for n := range imports {
		importedPkg := strings.TrimSpace(strings.Trim(imports[n].Path.Value, "\""))
		blockReasons := p.isBlockedPackageFromModFile(importedPkg)
		if blockReasons == nil {
			continue
		}
		for _, blockReason := range blockReasons {
			issues = append(issues, p.addError(fileSet, imports[n].Pos(), blockReason))
		}
	}
	return issues
}

func (p *processor) addError(fileset *token.FileSet, pos token.Pos, reason string) issue {
	position := fileset.Position(pos)
	return issue{
		fileName:   position.Filename,
		lineNumber: position.Line,
		position:   position,
		reason:     reason,
	}
}

func (p *processor) setBlockedModules() {
	blockedModules := make(map[string][]string, len(p.modfile.Require))
	currentModuleName := p.modfile.Module.Mod.Path
	lintedModules := p.modfile.Require
	replacedModules := p.modfile.Replace

	for i := range lintedModules {
		lintedModuleName := strings.TrimSpace(lintedModules[i].Mod.Path)
		lintedModuleVersion := strings.TrimSpace(lintedModules[i].Mod.Version)

		var isAllowed bool
		switch {
		case len(p.config.allowed.modules) == 0 && len(p.config.allowed.domains) == 0:
			isAllowed = true
		case p.config.allowed.isAllowedModuleDomain(lintedModuleName):
			isAllowed = true
		case p.config.allowed.isAllowedModule(lintedModuleName):
			isAllowed = true
		default:
			isAllowed = false
		}

		blockModuleReason := blockedModulesReason(p.config.blockedModules, lintedModuleName)
		blockVersionReason := blockedVersionsReason(p.config.blockedVersions, lintedModuleName)

		if !isAllowed && blockModuleReason == nil && blockVersionReason == nil {
			blockedModules[lintedModuleName] = append(blockedModules[lintedModuleName], blockReasonNotInAllowedList)
			continue
		}

		if blockModuleReason != nil && !blockModuleReason.isCurrentModuleARecommendation(currentModuleName) {
			blockedModules[lintedModuleName] = append(blockedModules[lintedModuleName],
				fmt.Sprintf("%s %s", blockReasonInBlockedList, blockModuleReason.message()))
		}

		if blockVersionReason != nil {
			isVersBlocked, err := blockVersionReason.isLintedModuleVersionBlocked(lintedModuleVersion)
			var msg string
			switch err {
			case nil:
				msg = fmt.Sprintf("%s %s", blockReasonInBlockedList, blockVersionReason.message(lintedModuleVersion))
			default:
				msg = fmt.Sprintf("%s %s", blockReasonInvalidVersionConstraint, err)
			}
			if isVersBlocked {
				blockedModules[lintedModuleName] = append(blockedModules[lintedModuleName], msg)
			}
		}
	}

	if p.config.localReplaceDirectives {
		for i := range replacedModules {
			replacedModuleOldName := strings.TrimSpace(replacedModules[i].Old.Path)
			replacedModuleNewName := strings.TrimSpace(replacedModules[i].New.Path)
			replacedModuleNewVersion := strings.TrimSpace(replacedModules[i].New.Version)

			if replacedModuleNewName != "" && replacedModuleNewVersion == "" {
				blockedModules[replacedModuleOldName] = append(blockedModules[replacedModuleOldName],
					blockReasonHasLocalReplaceDirective)
			}
		}
	}

	p.blockedModulesFromModFile = blockedModules
}

func (p *processor) isBlockedPackageFromModFile(packageName string) []string {
	for blockedModuleName, blockReasons := range p.blockedModulesFromModFile {
		if isPackageInModule(packageName, blockedModuleName) {
			formattedReasons := make([]string, 0, len(blockReasons))
			for _, blockReason := range blockReasons {
				formattedReasons = append(formattedReasons, fmt.Sprintf(blockReason, packageName))
			}
			return formattedReasons
		}
	}
	return nil
}

func isPackageInModule(pkg, mod string) bool {
	pkgPart := strings.Split(pkg, "/")
	modPart := strings.Split(mod, "/")

	pkgPartMatches := 0
	for i, m := range modPart {
		if len(pkgPart) > i && pkgPart[i] == m {
			pkgPartMatches++
		}
	}

	if pkgPartMatches != len(modPart) {
		return false
	}

	if len(pkgPart) > len(modPart) {
		if startsWithVersion.MatchString(pkgPart[len(modPart)]) {
			return false
		}
	}

	return true
}

func (a allowed) isAllowedModule(moduleName string) bool {
	for i := range a.modules {
		if strings.TrimSpace(moduleName) == strings.TrimSpace(a.modules[i]) {
			return true
		}
	}
	return false
}

func (a allowed) isAllowedModuleDomain(moduleName string) bool {
	for i := range a.domains {
		if strings.HasPrefix(strings.TrimSpace(strings.ToLower(moduleName)),
			strings.TrimSpace(strings.ToLower(a.domains[i]))) {
			return true
		}
	}
	return false
}

func (r blockedVersion) isLintedModuleVersionBlocked(lintedModuleVersion string) (bool, error) {
	if r.version == "" {
		return false, nil
	}

	constraint, err := semver.NewConstraint(r.version)
	if err != nil {
		return true, err
	}

	version, err := semver.NewVersion(lintedModuleVersion)
	if err != nil {
		return true, err
	}

	return constraint.Check(version), nil
}

func (r blockedVersion) message(lintedModuleVersion string) string {
	var sb strings.Builder
	_, _ = fmt.Fprintf(&sb, "version `%s` is blocked because it does not meet the version constraint `%s`.",
		lintedModuleVersion, r.version)

	if r.reason == "" {
		return sb.String()
	}

	_, _ = fmt.Fprintf(&sb, " %s.", strings.TrimRight(r.reason, "."))
	return sb.String()
}

func (r *blockedModule) isCurrentModuleARecommendation(currentModuleName string) bool {
	if r == nil {
		return false
	}
	for n := range r.recommendations {
		if strings.TrimSpace(currentModuleName) == strings.TrimSpace(r.recommendations[n]) {
			return true
		}
	}
	return false
}

func (r *blockedModule) message() string {
	var sb strings.Builder
	for i := range r.recommendations {
		switch {
		case len(r.recommendations) == 1:
			_, _ = fmt.Fprintf(&sb, "`%s` is a recommended module.", r.recommendations[i])
		case (i+1) != len(r.recommendations) && (i+1) == (len(r.recommendations)-1):
			_, _ = fmt.Fprintf(&sb, "`%s` ", r.recommendations[i])
		case (i + 1) != len(r.recommendations):
			_, _ = fmt.Fprintf(&sb, "`%s`, ", r.recommendations[i])
		default:
			_, _ = fmt.Fprintf(&sb, "and `%s` are recommended modules.", r.recommendations[i])
		}
	}

	if r.reason == "" {
		return sb.String()
	}

	if sb.Len() == 0 {
		_, _ = fmt.Fprintf(&sb, "%s.", strings.TrimRight(r.reason, "."))
	} else {
		_, _ = fmt.Fprintf(&sb, " %s.", strings.TrimRight(r.reason, "."))
	}
	return sb.String()
}

func blockedVersionsReason(blocked []map[string]blockedVersion, lintedModuleName string) *blockedVersion {
	for _, blockedModule := range blocked {
		for blockedModuleName, blockedVersion := range blockedModule {
			if strings.TrimSpace(lintedModuleName) == strings.TrimSpace(blockedModuleName) {
				return &blockedVersion
			}
		}
	}
	return nil
}

func blockedModulesReason(blocked []map[string]blockedModule, lintedModuleName string) *blockedModule {
	for _, blockedModule := range blocked {
		for blockedModuleName, blockedModule := range blockedModule {
			if strings.TrimSpace(lintedModuleName) == strings.TrimSpace(blockedModuleName) {
				return &blockedModule
			}
		}
	}
	return nil
}

var startsWithVersion = regexp.MustCompile(`^v[0-9]+`)
