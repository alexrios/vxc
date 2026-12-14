module example.com/gomodguard

go 1.24

require (
	github.com/gofrs/uuid v1.0.0
	github.com/mitchellh/go-homedir v1.1.0
	github.com/ryancurrah/gomodguard v1.4.1
	github.com/uudashr/go-module v1.0.0
)

replace (
	github.com/gofrs/uuid => ./stubs/uuid
	github.com/mitchellh/go-homedir => ./stubs/go-homedir
	github.com/ryancurrah/gomodguard => ./stubs/gomodguard
	github.com/uudashr/go-module => ./stubs/go-module
)
