package report

// Summarize fills r.Summary from the findings, the mutation result and the pass costs of r, coverage inflation included.
func (r *Report) Summarize() {
	defer r.Inflation()
	r.Summary = Summary{Findings: len(r.Findings), WallMS: sumPassWallMS(r.Passes)}
	if r.Mutation == nil {
		return
	}
	s := &r.Summary
	s.Mutants = len(r.Mutation.Mutants)
	r.Mutation.NoVerdict = r.Mutation.CountNoVerdict()
	s.NoVerdict = r.Mutation.NoVerdict
	s.ErroredPackages = len(r.Mutation.ErroredPackages())
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		switch m.Status {
		case Killed:
			s.Killed++
			if m.StackOverflow {
				s.StackOverflow++
			}
		case Nondeterministic:
			s.Nondeterministic++
		case TimedOut:
			s.TimedOut++
		case Survived:
			s.Survived++
			s.PseudoTested++
		}
	}
	if detected := s.Killed + s.TimedOut; detected+s.Survived > 0 {
		s.MutationScore = float64(detected) / float64(detected+s.Survived)
	}
	s.Candidates = len(r.Mutation.Candidates)
	for _, c := range r.Mutation.Candidates {
		s.CandidateWallMS += c.WallMS
	}
}

func sumPassWallMS(passes []Pass) int64 {
	var total int64
	for _, p := range passes {
		total += p.WallMS
	}
	return total
}
