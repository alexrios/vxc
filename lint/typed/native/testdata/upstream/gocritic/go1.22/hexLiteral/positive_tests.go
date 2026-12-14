package checker_test

func bad0X() {
	/*! prefer 0x over 0X, s/0X12/0x12/ */
	_ = 0X12 //@ diag("hexLiteral: prefer 0x over 0X, s/0X12/0x12/") diag("commentFormatting: put a space between `//` and comment text")
	/*! prefer 0x over 0X, s/0XEE/0xEE/ */
	_ = 0XEE //@ diag("hexLiteral: prefer 0x over 0X, s/0XEE/0xEE/") diag("commentFormatting: put a space between `//` and comment text")
	/*! prefer 0x over 0X, s/0Xaa/0xaa/ */
	_ = 0Xaa //@ diag("hexLiteral: prefer 0x over 0X, s/0Xaa/0xaa/") diag("commentFormatting: put a space between `//` and comment text")
}

func mixedLetterDigits() {
	/*! don't mix hex literal letter digits casing */
	_ = 0xfF //@ diag("hexLiteral: don't mix hex literal letter digits casing") diag("commentFormatting: put a space between `//` and comment text")
	/*! don't mix hex literal letter digits casing */
	_ = 0xFf //@ diag("hexLiteral: don't mix hex literal letter digits casing") diag("commentFormatting: put a space between `//` and comment text")
	/*! don't mix hex literal letter digits casing */
	_ = 0x11f0F //@ diag("hexLiteral: don't mix hex literal letter digits casing") diag("commentFormatting: put a space between `//` and comment text")
	/*! don't mix hex literal letter digits casing */
	_ = 0xff11FF //@ diag("hexLiteral: don't mix hex literal letter digits casing") diag("commentFormatting: put a space between `//` and comment text")
	/*! don't mix hex literal letter digits casing */
	_ = 0xabcdE //@ diag("hexLiteral: don't mix hex literal letter digits casing") diag("commentFormatting: put a space between `//` and comment text")
}
