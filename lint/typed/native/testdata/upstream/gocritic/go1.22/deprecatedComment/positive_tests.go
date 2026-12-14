package checker_test

/*! use `Deprecated: ` (note the casing) instead of `deprecated: ` */
// deprecated: part of the old API; use API v2 //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `deprecated: `")
func LowerCasePrefix() {}

/*! use `Deprecated: ` (note the casing) instead of `DEPRECATED: ` */
// DEPRECATED: part of the old API; use API v2 //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `DEPRECATED: `")
func UpperCasePrefix() {}

/*! use `:` instead of `,` in `Deprecated, ` */
// Deprecated, use XYZ instead. //@ diag("deprecatedComment: use `:` instead of `,` in `Deprecated, `")
func CommaInsteadOfColon() {}

// BadFormat1 is an example.
/*! the proper format is `Deprecated: <text>` */
// This function is deprecated, use XYZ instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
func BadFormat1() {}

// BadFormat2 is an example, too.
//
/*! the proper format is `Deprecated: <text>` */
// this function is deprecated, use XYZ instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
func BadFormat2() {}

// BadFormat3 is an example, too.
//
/*! the proper format is `Deprecated: <text>` */
// This type is deprecated, use XYZ instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
type BadFormat3 int

/*! the proper format is `Deprecated: <text>` */
// this type is deprecated, use XYZ instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
type badFormat4 int

/*! the proper format is `Deprecated: <text>` */
// deprecated! use something-else/a.f() instead //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
const BadFormat5 int = 10

//
//
/*! the proper format is `Deprecated: <text>` */
// deprecated use XYZ instead //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
const BadFormat6 int = 10

//
/*! the proper format is `Deprecated: <text>` */
// DEPRECATED. use XYZ instead //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
const BadFormat7 int = 10

//
// (This is why we're using case-insensitive patterns.)
//
/*! the proper format is `Deprecated: <text>` */
// Deprecated! USE ANYTHING INSTEAD! //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
const BadFormat8 = 10

//
// (This is why we're using case-insensitive patterns.)
//
/*! the proper format is `Deprecated: <text>` */
// [[deprecated]] //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
const BadFormat9 = 10

// BadFormat10 is an example, too.
//
/*! the proper format is `Deprecated: <text>` */
// ThIs TyPe iS DepRecateD, use foo instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
type BadFormat10 int

/*! use `Deprecated: ` (note the casing) instead of `DEPRECATED: ` */
// DEPRECATED: part of the old API; use API v2 //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `DEPRECATED: `")
func BadFormat11() {}

type badNestedDoc struct {
	/*! use `Deprecated: ` (note the casing) instead of `deprecated: ` */
	// deprecated: ha-ha //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `deprecated: `")
	foo struct {
		/*! use `:` instead of `,` in `Deprecated, ` */
		// Deprecated, first deprecated field //@ diag("deprecatedComment: use `:` instead of `,` in `Deprecated, `")
		field int

		/*! use `Deprecated: ` (note the casing) instead of `deprecated: ` */
		// deprecated: another one //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `deprecated: `")
		bar struct {
			/*! use `Deprecated: ` (note the casing) instead of `deprecated: ` */
			// deprecated: deprecated field //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `deprecated: `")
			field int
		}
	}
}

/*! typo in `Dprecated`; should be `Deprecated` */
// Dprecated: ... //@ diag("deprecatedComment: typo in `Dprecated`; should be `Deprecated`")
func withTypo1() {}

var (
	/*! typo in `Dprecated`; should be `Deprecated` */
	// Dprecated: ... //@ diag("deprecatedComment: typo in `Dprecated`; should be `Deprecated`")
	_ = 0

	/*! typo in `Derecated`; should be `Deprecated` */
	// Derecated: ... //@ diag("deprecatedComment: typo in `Derecated`; should be `Deprecated`")
	_ = 0

	/*! typo in `Depecated`; should be `Deprecated` */
	// Depecated: ... //@ diag("deprecatedComment: typo in `Depecated`; should be `Deprecated`")
	_ = 0

	/*! typo in `Deprcated`; should be `Deprecated` */
	// Deprcated: ... //@ diag("deprecatedComment: typo in `Deprcated`; should be `Deprecated`")
	_ = 0

	/*! typo in `Depreated`; should be `Deprecated` */
	// Depreated: ... //@ diag("deprecatedComment: typo in `Depreated`; should be `Deprecated`")
	_ = 0

	/*! typo in `Deprected`; should be `Deprecated` */
	// Deprected: ... //@ diag("deprecatedComment: typo in `Deprected`; should be `Deprecated`")
	_ = 0

	/*! typo in `Deprecaed`; should be `Deprecated` */
	// Deprecaed: ... //@ diag("deprecatedComment: typo in `Deprecaed`; should be `Deprecated`")
	_ = 0

	/*! typo in `Deprecatd`; should be `Deprecated` */
	// Deprecatd: ... //@ diag("deprecatedComment: typo in `Deprecatd`; should be `Deprecated`")
	_ = 0

	/*! typo in `Deprecate`; should be `Deprecated` */
	// Deprecate: ... //@ diag("deprecatedComment: typo in `Deprecate`; should be `Deprecated`")
	_ = 0

	/*! typo in `DeprEcate`; should be `Deprecated` */
	// DeprEcate: ... //@ diag("deprecatedComment: typo in `DeprEcate`; should be `Deprecated`")
	_ = 0

	/*! typo in `deprecate`; should be `Deprecated` */
	// deprecate: ... //@ diag("deprecatedComment: typo in `deprecate`; should be `Deprecated`")
	_ = 0

	/*! typo in `dePrecate`; should be `Deprecated` */
	// dePrecate: ... //@ diag("deprecatedComment: typo in `dePrecate`; should be `Deprecated`")
	_ = 0

	/*! typo in `Depekated`; should be `Deprecated` */
	// Depekated: ... //@ diag("deprecatedComment: typo in `Depekated`; should be `Deprecated`")
	_ = 0

	/*! typo in `DepeKated`; should be `Deprecated` */
	// DepeKated: ... //@ diag("deprecatedComment: typo in `DepeKated`; should be `Deprecated`")
	_ = 0

	/*! typo in `Derpecate`; should be `Deprecated` */
	// Derpecate: ... //@ diag("deprecatedComment: typo in `Derpecate`; should be `Deprecated`")
	_ = 0

	/*! typo in `DERPecate`; should be `Deprecated` */
	// DERPecate: ... //@ diag("deprecatedComment: typo in `DERPecate`; should be `Deprecated`")
	_ = 0

	/*! typo in `Depreacted`; should be `Deprecated` */
	// Depreacted: ... //@ diag("deprecatedComment: typo in `Depreacted`; should be `Deprecated`")
	_ = 0
)

/*! the proper format is `Deprecated: <text>` */
// NOTE: Deprecated. Use bar instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
func foo1() {
}

/*! the proper format is `Deprecated: <text>` */
// NOTE: Deprecated. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
func foo2() {
}

/*! the proper format is `Deprecated: <text>` */
// deprecated in 1.8: use bar instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
type foo3 string

/*! the proper format is `Deprecated: <text>` */
// deprecated in 1.11: use f instead. //@ diag("deprecatedComment: the proper format is `Deprecated: <text>`")
type foo4 string

// +k8s:deepcopy-gen:interfaces=k8s.io/apimachinery/pkg/runtime.Object

// ComponentStatusBad (and ComponentStatusList) holds the cluster validation info.
/*! use `Deprecated: ` (note the casing) instead of `DeprecaTEd: ` */
// DeprecaTEd: This API is deprecated in v1.19+ //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `DeprecaTEd: `")
type ComponentStatusBad struct {
	foo string
	// +optional
	bar string

	// +optional
	fooBard []string
}

// ComponentStatusList represents the list of component statuses
/*! use `Deprecated: ` (note the casing) instead of `DeprecaTed: ` */
// DeprecaTed: This API is deprecated in v1.19+ //@ diag("deprecatedComment: use `Deprecated: ` (note the casing) instead of `DeprecaTed: `")
type ComponentStatusListBad struct {
	string
	// +optional
	int

	Items []int
}

// This is a sentence.
/*! `Deprecated: ` notices should be in a dedicated paragraph, separated from the rest */
// Deprecated: use something else. //@ diag("deprecatedComment: `Deprecated: ` notices should be in a dedicated paragraph, separated from the rest")
func InSameParagraphAsPreviousSentence() {}
