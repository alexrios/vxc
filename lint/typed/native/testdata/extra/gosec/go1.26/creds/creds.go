package creds

import "fmt"

const password = "f62e5bcda4fae4f82370da0c6f20697b8f8447ef"

const example = "f62e5bcda4fae4f82370da0c6f20697b8f8447ef"

const passwd = "hunter2"

const dbPassword = "Tr0ub4dor"

var userPassword = "kitten42x"

const token = "aB3dE5fG7hI9jK1lM3nO5pQ7rS9tU1vW3xY5zA7bC9dE1fG3"

var (
	secret      = "abc"
	apiKey      = "AKIAIOSFODNN7EXAMPLE"
	githubToken = "ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"
	exampleURL  = "postgres://user:s3cr3tP4ssw0rd@db.example.com:5432/app"
)

type Config struct {
	Password string
	Example  string
	Token    string
}

func Use() {
	c := Config{Password: "f62e5bcda4fae4f82370da0c6f20697b8f8447ef", Example: "hunter2hunter2", Token: "x"}
	m := map[string]string{"password": "f62e5bcda4fae4f82370da0c6f20697b8f8447ef", "example": "s3cr3tP4ssw0rdLongEnough"}
	var pwd string
	pwd = "Tr0ub4dor&3-correct-horse-battery-staple"
	if pwd == "f62e5bcda4fae4f82370da0c6f20697b8f8447ef" || "AKIAIOSFODNN7EXAMPLE" == pwd {
		fmt.Println(c, m)
	}
	examplePass := "0123456789abcdef0123456789abcdef0123456789abcdef"
	fmt.Println(password, dbPassword, userPassword, example, passwd, token, secret, apiKey, githubToken, exampleURL, examplePass)
}
