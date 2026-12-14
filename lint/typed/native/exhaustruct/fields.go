package exhaustruct

import (
	"go/ast"
	"go/types"
	"reflect"
	"strings"
)

const (
	tagName          = "exhaustruct"
	optionalTagValue = "optional"
)

type field struct {
	Name     string
	Exported bool
	Optional bool
}

type fields []*field

func newFields(strct *types.Struct) fields {
	sf := make(fields, 0, strct.NumFields())
	for i := 0; i < strct.NumFields(); i++ {
		f := strct.Field(i)
		sf = append(sf, &field{
			Name:     f.Name(),
			Exported: f.Exported(),
			Optional: reflect.StructTag(strct.Tag(i)).Get(tagName) == optionalTagValue,
		})
	}
	return sf
}

func (sf fields) String() string {
	b := strings.Builder{}
	for i := 0; i < len(sf); i++ {
		if b.Len() != 0 {
			b.WriteString(", ")
		}
		b.WriteString(sf[i].Name)
	}
	return b.String()
}

func (sf fields) skipped(lit *ast.CompositeLit, onlyExported bool) fields {
	if len(lit.Elts) != 0 && !isNamedLiteral(lit) {
		if len(lit.Elts) == len(sf) {
			return nil
		}
		return sf[len(lit.Elts):]
	}

	em := make(map[string]bool, len(sf))
	for i := 0; i < len(sf); i++ {
		em[sf[i].Name] = false
	}
	res := make(fields, 0, len(sf))

	for i := 0; i < len(lit.Elts); i++ {
		kv, ok := lit.Elts[i].(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		em[k.Name] = true
	}

	for i := 0; i < len(sf); i++ {
		if em[sf[i].Name] || (!sf[i].Exported && onlyExported) || sf[i].Optional {
			continue
		}
		res = append(res, sf[i])
	}
	if len(res) == 0 {
		return nil
	}
	return res
}

func isNamedLiteral(lit *ast.CompositeLit) bool {
	_, ok := lit.Elts[0].(*ast.KeyValueExpr)
	return ok
}
