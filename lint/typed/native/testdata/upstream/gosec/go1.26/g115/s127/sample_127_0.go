package main

import "math"

// Issue #1501: three guarded conversion patterns inside a loop
func fetchData(ids []string, lastRunReps uint8) uint8 {
	repetitions := lastRunReps
	for len(ids) > 0 {
		payload := []byte{}
		calcReps := len(payload) / len(ids)

		repetitions = 255
		if calcReps > 0 && calcReps < math.MaxUint8 {
			repetitions = uint8(calcReps)
		}

		if calcReps < 0 || calcReps >= math.MaxUint8 {
			repetitions = 255
		} else {
			repetitions = uint8(calcReps)
		}

		if calcReps < 0 || calcReps >= math.MaxUint8 {
			return 0
		}
		repetitions = uint8(calcReps)
	}
	return repetitions
}
