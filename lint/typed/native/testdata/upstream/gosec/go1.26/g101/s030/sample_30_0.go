package main

func main() {
	_ = struct{ Password string }{ //@ diag("G101: Potential hardcoded credentials")
		Password: "f62e5bcda4fae4f82370da0c6f20697b8f8447ef",
	}
}
