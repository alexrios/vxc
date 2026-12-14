package main

type DBConfig struct {
	Password string
}

func main() {
	_ = &DBConfig{ //@ diag("G101: Potential hardcoded credentials")
		Password: "f62e5bcda4fae4f82370da0c6f20697b8f8447ef",
	}
}
