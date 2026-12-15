module github.com/versatile-sh/vxc/kit

go 1.27.3

require (
	github.com/versatile-sh/vxc/parser v0.5.0
	github.com/zeebo/xxh3 v1.2.0
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/mod v0.43.0
)

require golang.org/x/sys v0.51.0 // indirect

// Tags of an earlier history of this repository, published before v0.1.0.
retract [v0.2.0, v0.3.0]
