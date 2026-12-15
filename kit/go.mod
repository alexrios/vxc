module github.com/versatile-sh/vxc/kit

go 1.27.3

require (
	github.com/versatile-sh/vxc/parser v0.5.1
	github.com/zeebo/xxh3 v1.1.0
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/mod v0.43.0
)

require (
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	golang.org/x/sys v0.30.0 // indirect
)

// Tags of an earlier history of this repository, published before v0.1.0.
retract [v0.2.0, v0.3.0]
