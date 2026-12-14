package rules

import "github.com/versatile-sh/vxc/lint/typed/native/gosec/internal/core"

type definition struct {
	id     string
	create core.RuleBuilder
}

func definitions() []definition {
	return []definition{
		{"G101", newHardcodedCredentials},
		{"G102", newBindsToAllNetworkInterfaces},
		{"G103", newUsingUnsafe},
		{"G104", newNoErrorCheck},
		{"G106", newSSHHostKey},
		{"G107", newSSRFCheck},
		{"G108", newPprofCheck},
		{"G109", newIntegerOverflowCheck},
		{"G110", newDecompressionBombCheck},
		{"G111", newDirectoryTraversal},
		{"G112", newSlowloris},
		{"G114", newHTTPServeWithoutTimeouts},
		{"G116", newTrojanSource},
		{"G117", newSecretSerialization},
		{"G201", newSQLStrFormat},
		{"G202", newSQLStrConcat},
		{"G203", newTemplateCheck},
		{"G204", newSubproc},
		{"G301", newMkdirPerms},
		{"G302", newFilePerms},
		{"G303", newBadTempFile},
		{"G304", newReadFile},
		{"G305", newArchive},
		{"G306", newWritePerms},
		{"G307", newOsCreatePerms},
		{"G401", newUsesWeakCryptographyHash},
		{"G402", newIntermediateTLSCheck},
		{"G403", newWeakKeyStrength},
		{"G404", newWeakRandCheck},
		{"G405", newUsesWeakCryptographyEncryption},
		{"G406", newUsesWeakDeprecatedCryptographyHash},
		{"G501", newBlocklistedImportMD5},
		{"G502", newBlocklistedImportDES},
		{"G503", newBlocklistedImportRC4},
		{"G504", newBlocklistedImportCGI},
		{"G505", newBlocklistedImportSHA1},
		{"G506", newBlocklistedImportMD4},
		{"G507", newBlocklistedImportRIPEMD160},
		{"G601", newImplicitAliasing},
	}
}

// Generate returns the AST rules that no filter turns off, in gosec order; a filter returns true for the ids it turns
// off.
func Generate(filters ...func(string) bool) []core.RuleSpec {
	var out []core.RuleSpec
	for _, d := range definitions() {
		if !filtered(d.id, filters) {
			out = append(out, core.RuleSpec{ID: d.id, Builder: d.create})
		}
	}
	return out
}

func filtered(id string, filters []func(string) bool) bool {
	for _, f := range filters {
		if f(id) {
			return true
		}
	}
	return false
}
