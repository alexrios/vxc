package rules

var matcherOnlyRules = Rules{
	&HaveLen0{},
	&EqualBoolRule{},
	&EqualNilRule{},
	&DoubleNegativeRule{},

	&SimplifyNotRule{},
}

func getMatcherOnlyRules() Rules {
	return matcherOnlyRules
}
