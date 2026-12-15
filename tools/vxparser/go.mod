module github.com/versatile-sh/vxc/tools/vxparser

go 1.27.3

require (
	github.com/versatile-sh/vxc/kit v0.5.1
	github.com/versatile-sh/vxc/lint v0.5.1
	github.com/versatile-sh/vxc/parser v0.5.1
)

require golang.org/x/mod v0.43.0 // indirect

replace (
	github.com/versatile-sh/vxc/kit => ../../kit
	github.com/versatile-sh/vxc/lint => ../../lint
	github.com/versatile-sh/vxc/parser => ../../parser
)
