package scale

import "math"

const (
	minExponent = 1.8
	maxLowerCI  = 1.3
)

var tCritical = [...]float64{0, 12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228, 2.201, 2.179, 2.160, 2.145, 2.131, 2.120, 2.110, 2.101, 2.093, 2.086, 2.080, 2.074, 2.069, 2.064, 2.060, 2.056, 2.052, 2.048, 2.045, 2.042}

type fit struct {
	Exp    float64
	Lo     float64
	Hi     float64
	Points int
}

func tFor(df int) float64 {
	switch {
	case df < 1:
		return math.Inf(1)
	case df < len(tCritical):
		return tCritical[df]
	}
	return 1.96
}

func fitExponent(sizes []int, samples [][]int64) (fit, bool) {
	var xs, ys []float64
	for i, row := range samples {
		if i >= len(sizes) {
			break
		}
		for _, v := range row {
			xs = append(xs, math.Log(float64(sizes[i])))
			ys = append(ys, math.Log(math.Max(float64(v), 1)))
		}
	}
	return regress(xs, ys)
}

func regress(xs, ys []float64) (fit, bool) {
	n := len(xs)
	if n < 4 {
		return fit{}, false
	}
	var mx, my float64
	for i := range xs {
		mx += xs[i]
		my += ys[i]
	}
	mx /= float64(n)
	my /= float64(n)
	var sxx, sxy float64
	for i := range xs {
		sxx += (xs[i] - mx) * (xs[i] - mx)
		sxy += (xs[i] - mx) * (ys[i] - my)
	}
	if sxx == 0 {
		return fit{}, false
	}
	b := sxy / sxx
	a := my - b*mx
	var sse float64
	for i := range xs {
		r := ys[i] - (a + b*xs[i])
		sse += r * r
	}
	se := math.Sqrt(sse / float64(n-2) / sxx)
	half := tFor(n-2) * se
	return fit{Exp: b, Lo: b - half, Hi: b + half, Points: n}, true
}

func proven(f fit) bool {
	return f.Exp >= minExponent && f.Lo > maxLowerCI
}

func lnInt(n int) float64 {
	return math.Log(math.Max(float64(n), 1))
}
