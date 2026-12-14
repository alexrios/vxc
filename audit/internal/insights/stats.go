package insights

import "math"

// WilsonLower is the lower bound of the 95 percent Wilson score interval for k successes in n trials.
func WilsonLower(k, n int) float64 {
	if n == 0 {
		return 0
	}
	const z = 1.96
	nf := float64(n)
	p := float64(k) / nf
	z2 := z * z
	center := p + z2/(2*nf)
	margin := z * math.Sqrt(p*(1-p)/nf+z2/(4*nf*nf))
	return (center - margin) / (1 + z2/nf)
}
