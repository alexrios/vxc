package order

import (
	"net"
	"os"
	"strconv"
	"testing"
)

var addr string

func TestMain(m *testing.M) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr = "127.0.0.1:" + strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	os.Exit(m.Run())
}

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("add")
	}
	if Sub(5, 3) != 2 {
		t.Fatal("sub")
	}
}

func TestProvider(t *testing.T) {
	if _, err := net.Listen("tcp", addr); err != nil {
		t.Fatal(err)
	}
	if Add(2, 3) != 5 {
		t.Fatal("add")
	}
}

func TestDependent(t *testing.T) {
	if err := Ping(addr); err != nil {
		t.Fatal(err)
	}
	if Add(2, 3) != 5 {
		t.Fatal("add")
	}
}
