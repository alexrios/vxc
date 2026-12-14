package p_test

import _ "github.com/mod/blocked" //@ diag("import of package `github.com/mod/blocked` is blocked because the module is in the blocked modules list.")
