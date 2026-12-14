package config

import (
	_ "embed"
	"sync"
)

var defaultConfigFiles = []string{
	".godoc-lint.yaml",
	".godoc-lint.yml",
	".godoc-lint.json",
	".godoclint.yaml",
	".godoclint.yml",
	".godoclint.json",
}

//go:embed default.yaml
var defaultConfigYAML []byte

var getDefaultPlainConfig = sync.OnceValue(func() *PlainConfig {
	pcfg, _ := FromYAML(defaultConfigYAML)
	return pcfg
})
