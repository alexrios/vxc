package build

// Format names the binary format of the native build; every kept-binary, object-cache and result key carries it.
// A change to test/build that can change a compiled archive or a test binary bumps it, then records it in testdata/format.
const Format = "4"
