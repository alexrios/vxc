package main

func main() {
	_ = struct{ SomeKey string }{ //@ diag("G101: Potential hardcoded credentials: AWS API Key")
		SomeKey: "AKIAI44QH8DHBEXAMPLE",
	}
}
