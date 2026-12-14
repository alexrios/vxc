package actual

import (
	gotypes "go/types"

	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/gomegainfo"
	"github.com/versatile-sh/vxc/lint/typed/native/ginkgolinter/internal/typecheck"
)

func getAsyncFuncArg(sig *gotypes.Signature) ArgPayload {
	argType := FuncSigArgType
	if sig.Results().Len() == 1 {
		if typecheck.ImplementsError(sig.Results().At(0).Type().Underlying()) {
			argType |= ErrFuncActualArgType | ErrorTypeArgType
		}
	}

	if sig.Params().Len() > 0 {
		arg := sig.Params().At(0).Type()
		if sig.Results().Len() == 0 {
			if gomegainfo.IsGomegaType(arg) {
				argType |= FuncSigArgType | GomegaParamArgType
			}
			if typecheck.ImplementsTB(arg) {
				argType |= FuncSigArgType | TBParamArgType
			}
		}
	}

	if sig.Results().Len() > 1 {
		argType |= FuncSigArgType | MultiRetsArgType
	}

	return &FuncSigArgPayload{argType: argType}
}

// FuncSigArgPayload is the func sig arg payload.
type FuncSigArgPayload struct {
	argType ArgType
}

// ArgType returns the arg type.
func (f FuncSigArgPayload) ArgType() ArgType {
	return f.argType
}
