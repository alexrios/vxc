package main

type Config struct {
	Username string
	Password string
}

func main() {
	_ = Config{ //@ diag("G101: Potential hardcoded credentials")
		Username: "admin",
		Password: "f62e5bcda4fae4f82370da0c6f20697b8f8447ef",
	}
}
