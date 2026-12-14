package main

func main() {
	_ = map[string]string{ //@ diag("G101: Potential hardcoded credentials: AWS Temporary Access Key")
		"aws_access_key": "ASIAI44QH8DHBEXAMPLE",
	}
}
