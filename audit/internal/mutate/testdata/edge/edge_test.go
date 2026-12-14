package edge

import "testing"

func TestClassifyBulk(t *testing.T) {
	if Classify(1, 5) != 0 || Classify(9, 5) != 1 {
		t.Fatal("bulk")
	}
}

func TestClassifyBulkAgain(t *testing.T) {
	if Classify(1, 5) != 0 || Classify(9, 5) != 1 {
		t.Fatal("bulk again")
	}
}

func TestClassifyBoundary(t *testing.T) {
	if Classify(5, 5) != 2 {
		t.Fatal("boundary")
	}
}
