package nested

type Outer struct {
	Inner struct {
		ID   int `json:"id" db:"id"`
		Name string `json:"name"`
	} `json:"inner"`
	Other string `json:"other" yaml:"other_long_key"`
}
