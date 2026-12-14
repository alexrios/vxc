package p

import _ "github.com/mod/blocked"     //@ diag("import of package `github.com/mod/blocked` is blocked because the module is in the blocked modules list.")
import _ "github.com/mod/blocked/sub" //@ diag("import of package `github.com/mod/blocked/sub` is blocked because the module is in the blocked modules list.")
import _ "github.com/mod/blocked/v2"
import _ "github.com/mod/versioned" //@ diag("import of package `github.com/mod/versioned` is blocked because the module is in the blocked modules list. version `v1.5.0` is blocked because it does not meet the version constraint `< 2.0.0`. too old.")
import _ "github.com/mod/newer"
import _ "github.com/mod/rec1" //@ diag("import of package `github.com/mod/rec1` is blocked because the module is in the blocked modules list. `github.com/mod/better` is a recommended module.")
import _ "github.com/mod/rec2" //@ diag("import of package `github.com/mod/rec2` is blocked because the module is in the blocked modules list. version `v1.2.0` is blocked because it does not meet the version constraint `>= 1.0.0`. `github.com/mod/a` and `github.com/mod/b` are recommended modules. 100% sure.")
import _ "github.com/mod/rec3" //@ diag("import of package `github.com/mod/rec3` is blocked because the module is in the blocked modules list. `github.com/mod/a`, `github.com/mod/b` and `github.com/mod/c` are recommended modules. use ours.")
import _ "github.com/mod/exempt"
import _ "github.com/mod/free"
