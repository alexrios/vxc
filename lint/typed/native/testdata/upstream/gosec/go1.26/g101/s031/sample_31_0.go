package main

func main() {
	_ = map[string]string{ //@ diag("G101: Potential hardcoded credentials")
		"password": "f62e5bcda4fae4f82370da0c6f20697b8f8447ef",
	}
}
