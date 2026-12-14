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

func setupServer() {
	config := &ServerConfig{}
	config.PublicKeyCallback = func(conn ConnMetadata, key PublicKey) (*Permissions, error) {
		if isAuthorized(key) {
			return &Permissions{}, nil
		}
		return nil, nil
	}
	_ = config
}

func isAuthorized(key PublicKey) bool {
	return true
}
