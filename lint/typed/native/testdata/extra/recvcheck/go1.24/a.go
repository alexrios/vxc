package a

type Mixed struct{ n int }

func (m *Mixed) Set() { m.n = 1 }

func (Mixed) Get() int { return 1 }

type Decoded struct{ n int }

func (d *Decoded) UnmarshalJSON(b []byte) error { d.n = len(b); return nil }

func (Decoded) String() string { return "d" }

type Wild struct{}

func (w *Wild) Encode() {}

func (Wild) Decode() {}

type Plain struct{}

func (p Plain) A() {}

func (p Plain) B() {}
