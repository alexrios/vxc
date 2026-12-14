package p

import _ "github.com/pfx/exact"    //@ diag("import of package `github.com/pfx/exact` is blocked because the module is in the blocked modules list. exact wins.")
import _ "github.com/pfx/deep/one" //@ diag("import of package `github.com/pfx/deep/one` is blocked because the module is in the blocked modules list. deepest prefix.")
import _ "github.com/pfx/other"    //@ diag("import of package `github.com/pfx/other` is blocked because the module is in the blocked modules list. any prefix.")
import _ "github.com/rx/one"       //@ diag("import of package `github.com/rx/one` is blocked because the module is in the blocked modules list. regex one.")
import _ "github.com/rx/three"     //@ diag("import of package `github.com/rx/three` is blocked because the module is in the blocked modules list. regex any.")
import _ "github.com/casemod/x"    //@ diag("import of package `github.com/casemod/x` is blocked because the module is in the blocked modules list.")
import _ "github.com/free/lib"
