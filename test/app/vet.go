package app

import (
	"context"
	"slices"
	"strings"

	"github.com/versatile-sh/vxc/kit/config"
)

var lintFileNames = []string{".vxlint.yml", ".vxlint.yaml"}

var vxlintCovers = map[string][]string{
	"all":      {"errorsas", "printf"},
	"govet":    {"errorsas", "printf"},
	"errorsas": {"errorsas"},
	"printf":   {"printf"},
}

func vetFlag(ctx context.Context, mode, root string, goFlags []string) []string {
	if mode == "on" || slices.ContainsFunc(goFlags, func(f string) bool { return strings.HasPrefix(strings.TrimLeft(f, "-"), "vet") }) {
		return goFlags
	}
	var left []string
	if mode == "auto" {
		set, err := toolchainVetSet(ctx, root)
		if err != nil {
			return goFlags
		}
		covered := typedCoverage(root)
		left = slices.DeleteFunc(slices.Clone(set.Default), func(a string) bool { return slices.Contains(covered, a) })
		if len(left) == len(set.Default) {
			return goFlags
		}
	}
	vet := "-vet=off"
	if len(left) > 0 {
		vet = "-vet=" + strings.Join(left, ",")
	}
	return append([]string{vet}, goFlags...)
}

func typedCoverage(root string) []string {
	var cfg struct {
		Typed []string `yaml:"typed"`
	}
	src, err := config.Resolve(root, root, "lint", func() (string, error) { return config.Nearest(root, root, lintFileNames) }, nil)
	if err != nil || !src.Found || src.Section.Decode(&cfg) != nil {
		return nil
	}
	var out []string
	for _, t := range cfg.Typed {
		out = append(out, vxlintCovers[t]...)
	}
	return out
}
