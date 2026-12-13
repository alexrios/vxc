//go:build !race

package main

// initAllocsBudget is the count of a plain build; budget_race_test.go holds the one of a race build.
const initAllocsBudget = 26200
