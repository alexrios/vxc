package p

import _ "github.com/loc/sib"
import _ "github.com/loc/unused/sub" //@ diag("import of package `github.com/loc/unused/sub` is blocked because the module has a local replace directive.")
import _ "github.com/loc/ok"
