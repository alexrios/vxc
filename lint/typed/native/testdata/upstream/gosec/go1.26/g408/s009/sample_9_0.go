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

func authenticateKey(conn ConnMetadata, key PublicKey) (*Permissions, error) {
	// This is a module-level function, not a closure
	return &Permissions{}, nil
}

func setupServer() {
	config := &ServerConfig{}
	config.PublicKeyCallback = authenticateKey
	_ = config
}
