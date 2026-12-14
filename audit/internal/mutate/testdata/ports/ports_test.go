package ports

import (
	"net"
	"testing"
	"time"
)

func TestBindsFixedPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:38917")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	time.Sleep(60 * time.Millisecond)
	if Double(2) != 4 || Weak(100) != true {
		t.Fatal("wrong")
	}
}

func TestPos(t *testing.T) {
	if !Pos(5) || Pos(-5) {
		t.Fatal("wrong")
	}
}
