//go:build race

package main

import "github.com/versatile-sh/vxc/kit/inittrace"

// initAllocsBudget is the count of a race build: the race runtime adds about 1300 init allocations to a plain build.
const initAllocsBudget = 27295 + inittrace.Margin
