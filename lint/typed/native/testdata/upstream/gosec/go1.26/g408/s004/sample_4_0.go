package main

// Mock ssh types for testing
type PublicKey interface {
	Marshal() []byte
}

type ConnMetadata interface {
	User() string
}

type Permissions struct {
	Extensions map[string]string
}

type ServerConfig struct {
	PublicKeyCallback func(ConnMetadata, PublicKey) (*Permissions, error)
}

type Session struct {
	Auth struct {
		LastKey PublicKey
	}
}

func setupServer() {
	session := &Session{}
	config := &ServerConfig{}
	config.PublicKeyCallback = func(conn ConnMetadata, key PublicKey) (*Permissions, error) { //@ diag("G408: Stateful misuse of ssh.PublicKeyCallback leading to auth bypass")
		session.Auth.LastKey = key
		return &Permissions{}, nil
	}
	_ = config
}
