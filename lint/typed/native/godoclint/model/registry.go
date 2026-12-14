package model

// Registry implements a registry of rules.
type Registry interface {
	Add(Checker)

	List() []Checker

	GetCoveredRules() RuleSet
}
