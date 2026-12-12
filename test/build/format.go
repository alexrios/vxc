package build

// Format names the binary format of the native build; every kept-binary, object-cache and result key carries it.
// A change to a package of the test/build import closure or to the link-argument code of test/app that can change a binary bumps it.
const Format = "2"
