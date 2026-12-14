package config

import "github.com/versatile-sh/vxc/lint/typed/native/ireturn/internal/types"

type rejectConfig struct {
	*defaultConfig
}

func rejectAll(patterns []string) *rejectConfig {
	return &rejectConfig{&defaultConfig{List: patterns}}
}

func (rc *rejectConfig) IsValid(i types.IFace) bool {
	return !rc.Has(i)
}
