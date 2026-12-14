package hang

import "testing"

func TestStepReachesTenA(t *testing.T) {
	for i := 0; i != 10; i = Step(i) {
	}
}

func TestStepReachesTenB(t *testing.T) {
	for i := 0; i != 10; i = Step(i) {
	}
}
