module example.com/gomod

go 1.24

godebug default=go1.21

exclude example.com/bad v1.0.0

replace example.com/a => example.com/a v1.2.3

replace example.com/c v1.0.0 => example.com/c v1.1.0

retract v1.0.0

retract (
	v1.0.1 // reason
	v1.0.2
)
