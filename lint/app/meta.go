package app

import (
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/output"
	"github.com/versatile-sh/vxc/lint/rules"
)

// VetProtocol is the revision of the vet worker protocol and of the findings vxtest reads from vxlint; bump it with any change of either.
const VetProtocol = 2

// Version returns the module version recorded at build time: a tag under go install, (devel) from a checkout.
func Version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

var sarifLevel = map[config.Level]string{config.Off: "none", config.Warn: "warning", config.Error: "error"}

func outputMeta() output.Meta {
	var defaults *rules.Config
	meta := output.Meta{Version: Version(), Rules: map[string]output.Rule{}, ReadFile: readSource}
	for id, summary := range rules.Summaries {
		meta.Rules[id] = output.Rule{Summary: summary, HelpURI: rules.HelpURI(id), Level: sarifLevel[defaults.Level(id, "")], Category: rules.Categories[id]}
	}
	return meta
}

func readSource(path string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(path))
}
