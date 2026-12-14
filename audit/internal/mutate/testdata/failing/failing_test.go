package failing

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("Add(2, 3) != 5")
	}
}

func TestAddAgain(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("Add(2, 3) != 5")
	}
}

func TestClamp(t *testing.T) {
	Clamp(9, 0, 5)
}

func TestBrokenEnvironment(t *testing.T) {
	Add(1, 1)
	t.Fatal("fails before any mutation")
}
