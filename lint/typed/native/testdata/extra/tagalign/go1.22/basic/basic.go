package basic

type Unaligned struct {
	Name string `json:"name" xml:"n"`
	Age  int    `json:"age"`
	Long string `json:"very_long_name" yaml:"x"`
}

type Unsorted struct {
	A string `yaml:"a" json:"a"`
	B int    `xml:"b" json:"b" yaml:"c"`
}

type Clean struct {
	Name string `json:"name" yaml:"name"`
}

type Empty struct {
	X int
}
