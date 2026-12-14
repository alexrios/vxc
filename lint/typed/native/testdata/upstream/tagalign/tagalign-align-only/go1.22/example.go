package testdata

type FooBar struct {
	Foo    int    `json:"foo"        validate:"required"`                    //@ diag(`tag is not aligned, should be: json:"foo"`)
	Bar    string `json:"___bar___,omitempty"  validate:"required"`          //@ diag(`json:"___bar___,omitempty" validate:"required"`)
	FooFoo int8   `json:"foo_foo"    validate:"required"      yaml:"fooFoo"` //@ diag(`tag is not aligned, should be: json:"foo_foo"`)
	BarBar int    `json:"bar_bar"         validate:"required"`               //@ diag(`tag is not aligned, should be: json:"bar_bar"`)
	FooBar struct {
		Foo    int    `json:"foo"    yaml:"foo"     validate:"required"` //@ diag(`tag is not aligned, should be: json:"foo"    yaml:"foo"          validate:"required"`)
		Bar222 string `json:"bar222"   validate:"required"  yaml:"bar"`  //@ diag(`tag is not aligned, should be: json:"bar222" validate:"required" yaml:"bar"`)
	} `json:"foo_bar" validate:"required"`
	FooFooFoo struct {
		BarBarBar struct {
			BarBarBarBar    string `json:"bar_bar_bar_bar" validate:"required"`                //@ diag(`json:"bar_bar_bar_bar"     validate:"required"`)
			BarBarBarFooBar string `json:"bar_bar_bar_foo_bar" yaml:"bar" validate:"required"` //@ diag(`tag is not aligned, should be: json:"bar_bar_bar_foo_bar" yaml:"bar"          validate:"required"`)
		} `json:"bar_bar_bar" validate:"required"`
	}
	BarFooBarFoo struct{}
	// test comment
	// test commnet 2
	BarFoo    string `json:"bar_foo" validate:"required"` //@ diag(`tag is not aligned, should be: json:"bar_foo"     validate:"required"`)
	BarFooBar string `json:"bar_foo_bar" validate:"required"`
}
