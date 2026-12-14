package bound

import (
	"testing"
	"time"
)

func spin() {
	time.Sleep(250 * time.Millisecond)
}

func TestAdultFar(t *testing.T) {
	if !Adult(30) || Adult(5) {
		t.Fatal("wrong")
	}
}

func TestAdultEdge(t *testing.T) {
	spin()
	if !Adult(18) || Adult(17) || !Adult(30) || Adult(5) {
		t.Fatal("wrong")
	}
}

func TestTotal(t *testing.T) {
	if Total(2, 3) != 5 {
		t.Fatal("wrong")
	}
}

func TestScale(t *testing.T) {
	if Scale(4) != 12 {
		t.Fatal("wrong")
	}
}

func TestRate(t *testing.T) {
	if Rate(7, 2) != 3 {
		t.Fatal("wrong")
	}
}

func TestInRange(t *testing.T) {
	if !InRange(5, 5, 9) || !InRange(9, 5, 9) || !InRange(7, 5, 9) || InRange(4, 5, 9) || InRange(10, 5, 9) {
		t.Fatal("wrong")
	}
}

func TestPick(t *testing.T) {
	if !Pick([]int{1, 2}, 1) || Pick([]int{1, 2}, 2) || Pick([]int{0}, 0) {
		t.Fatal("wrong")
	}
}

func TestBelow(t *testing.T) {
	if !Below(1, 2) || Below(2, 2) {
		t.Fatal("wrong")
	}
}

func TestLabel(t *testing.T) {
	if Label("a") != "a!" {
		t.Fatal("wrong")
	}
}

func TestCount(t *testing.T) {
	if Count([]int{1, 2}) != 2 {
		t.Fatal("wrong")
	}
}
