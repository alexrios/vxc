package p

import _ "github.com/ok/exact"
import _ "github.com/ok/exact2" //@ diag("import of package `github.com/ok/exact2` is blocked because the module is in the blocked modules list.")
import _ "github.com/ok/versioned"
import _ "github.com/ok/versioned/v2" //@ diag("import of package `github.com/ok/versioned/v2` is blocked because the module is not in the allowed modules list.")
import _ "github.com/ok/strict"       //@ diag("import of package `github.com/ok/strict` is blocked because version `v1.4.0` does not meet the allowed version constraint `< 1.0.0`.")
import _ "github.com/ok/pfx/deep"
import _ "github.com/rx/old" //@ diag("import of package `github.com/rx/old` is blocked because version `v0.5.0` does not meet the allowed version constraint `> 1.0.0`.")
import _ "github.com/rx/new"
import _ "github.com/not/listed" //@ diag("import of package `github.com/not/listed` is blocked because the module is not in the allowed modules list.")
