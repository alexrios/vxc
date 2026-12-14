// Package ginkgoinfo is part of the ginkgolinter translation.
package ginkgoinfo

import (
	gotypes "go/types"
	"strings"
)

const (
	ctxTypeName     = "context.Context"
	ginkgoCtxSuffix = "github.com/onsi/ginkgo/v2/internal.SpecContext"
)

// IsGinkgoContext reports whether ginkgo context.
func IsGinkgoContext(t gotypes.Type) bool {
	maybeCtx := gotypes.Unalias(t)

	typeName := maybeCtx.String()
	if typeName == ctxTypeName {
		return true
	}

	if strings.HasSuffix(typeName, ginkgoCtxSuffix) {
		return true
	}

	return false
}
