package report

const msPerMinute = 60000.0

// ApplyCost fills the cost fields of r.Summary from the measured test wall times at usdPerMinute and runsPerMonth.
// Call it after Summarize, which resets the summary.
func (r *Report) ApplyCost(usdPerMinute float64, runsPerMonth int) {
	m := r.Mutation
	if m == nil {
		return
	}
	var baseline int64
	for _, t := range m.Tests {
		baseline += t.WallMS
	}
	r.Summary.SavedPerRunMS = savedPerRunMS(m)
	r.Summary.CostPerRunUSD = float64(baseline) / msPerMinute * usdPerMinute
	r.Summary.SavedPerMonthUSD = float64(r.Summary.SavedPerRunMS) / msPerMinute * usdPerMinute * float64(runsPerMonth)
}

func savedPerRunMS(m *Mutation) int64 {
	var total int64
	if m.Prune != nil && m.Prune.Proven {
		for _, t := range m.Prune.Removed {
			total += t.WallMS
		}
		return total
	}
	for _, c := range m.Candidates {
		total += c.WallMS
	}
	return total
}
