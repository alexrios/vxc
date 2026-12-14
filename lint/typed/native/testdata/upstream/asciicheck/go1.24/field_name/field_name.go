package testdata

type _ struct {
	Tést     int //@ diag(re`identifier "Tést" contain non-ASCII character: U\+00E9 'é'`)
	_, Tést2 int //@ diag(re`identifier "Tést2" contain non-ASCII character: U\+00E9 'é'`)
}
