package per_individual

const (
	InvalidIotaDeclMultipleAbove   = "above" //@ diag(re"InvalidIotaDeclMultipleAbove is a const with r-val in same const block as iota. keep iotas in separate const blocks")
	InvalidIotaDeclMultipleNotZero = iota
	InvalidIotaDeclMultipleNotOne
	InvalidIotaDeclMultipleBetween = "between" //@ diag(re"InvalidIotaDeclMultipleBetween is a const with r-val in same const block as iota. keep iotas in separate const blocks")
	InvalidIotaDeclMultipleNotTwo
	InvalidIotaDeclMultipleBelow = "below" //@ diag(re"InvalidIotaDeclMultipleBelow is a const with r-val in same const block as iota. keep iotas in separate const blocks")
)
