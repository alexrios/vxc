// Package config holds the allow and reject lists of the ireturn port.
package config

import "github.com/versatile-sh/vxc/lint/typed/native/ireturn/internal/types"

type allowConfig struct {
	*defaultConfig
}

func allowAll(patterns []string) *allowConfig {
	return &allowConfig{&defaultConfig{List: patterns}}
}

func (ac *allowConfig) IsValid(i types.IFace) bool {
	return ac.Has(i)
}
