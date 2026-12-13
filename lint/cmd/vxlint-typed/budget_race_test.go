//go:build race

package main

import "github.com/versatile-sh/vxc/kit/inittrace"

const initAllocsBudget = 27295 + inittrace.Margin
