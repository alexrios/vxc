package main

func main() {
	_ = struct{ Password string }{
		Password: "secret", // low entropy
	}
}
