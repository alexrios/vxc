module github.com/versatile-sh/vxc/fmt

go 1.27.3

require (
	github.com/BurntSushi/toml v1.6.0
	github.com/daixiang0/gci v0.14.0
	github.com/dave/dst v0.28.0
	github.com/versatile-sh/vxc/kit v0.4.0
	github.com/versatile-sh/vxc/parser v0.4.0
	github.com/zeebo/xxh3 v1.1.0
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/mod v0.43.0
	golang.org/x/sync v0.25.0
	golang.org/x/tools v0.53.0
	mvdan.cc/gofumpt v0.12.0
)

require (
	github.com/hexops/gotextdiff v1.0.3 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	go.uber.org/atomic v1.7.0 // indirect
	go.uber.org/multierr v1.6.0 // indirect
	go.uber.org/zap v1.24.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

// Tags of an earlier history of this repository, published before v0.1.0.
retract [v0.2.0, v0.3.0]
