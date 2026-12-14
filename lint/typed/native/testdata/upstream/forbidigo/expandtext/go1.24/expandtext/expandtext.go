package testdata

import (
	"fmt"
	alias "fmt"

	anotherpkg "example.com/another/pkg"
	somepkg "example.com/some/pkg"
	"example.com/some/renamedpkg" // Package name is "renamed".
	. "example.com/some/thing"
)

func myCustom() somepkg.CustomType {
	return somepkg.CustomType{}
}

var myCustomFunc = myCustom

type myCustomStruct struct {
	somepkg.CustomType
}

type myCustomInterface interface {
	AlsoForbidden() *somepkg.Result
}

var forbiddenFunctionRef = somepkg.Forbidden //@ diag(re`somepkg.Forbidden.*forbidden by pattern .*\^pkg.*Forbidden`)

var forbiddenVariableRef = Shiny      //@ diag(re`Shiny.*forbidden by pattern.*\^Shiny`)
var forbiddenVariableRef2 = AlsoShiny //@ diag(re`Shiny.*forbidden by pattern.*\^AlsoShiny`)

func Foo() {
	fmt.Println("here I am") //@ diag(re`forbidden by pattern`)
	fmt.Printf("this is ok") //permit:fmt.Printf // this is ok
	print("not ok")          //@ diag(re`forbidden by pattern`)
	println("also not ok")   //@ diag(re`forbidden by pattern`)
	alias.Println("hello")   //@ diag(re`forbidden by pattern`)
	somepkg.Forbidden()      //@ diag(re`somepkg.Forbidden.*forbidden by pattern .*\^pkg.*Forbidden`)

	c := somepkg.CustomType{}
	c.AlsoForbidden()           //@ diag(re`c.AlsoForbidden.*forbidden by pattern.*\^pkg..CustomType.*Forbidden`)
	_ = c.AlsoForbidden().Value //@ diag(re`c.AlsoForbidden.*forbidden by pattern.*\^pkg..CustomType.*Forbidden`)

	// Selector expression with result of function call in package.
	somepkg.NewCustom().AlsoForbidden() //@ diag(re`somepkg.NewCustom...AlsoForbidden.*forbidden by pattern.*\^pkg..CustomType.*Forbidden`)

	// Selector expression with result of normal function call.
	myCustom().AlsoForbidden() //@ diag(re`myCustom...AlsoForbidden.*forbidden by pattern.*\^pkg..CustomType.*Forbidden`)

	// Selector expression with result of normal function call.
	myCustomFunc().AlsoForbidden() //@ diag(re`myCustomFunc...AlsoForbidden.*forbidden by pattern.*\^pkg..CustomType.*Forbidden`)

	// Type alias and pointer.
	c2 := &anotherpkg.CustomTypeAlias{}
	c2.AlsoForbidden() //@ diag(re`c2.AlsoForbidden.*forbidden by pattern.*\^pkg..CustomType.*Forbidden`)

	// Interface.
	var ci somepkg.CustomInterface
	ci.StillForbidden() //@ diag(re`ci.StillForbidden.*forbidden by pattern.*\^pkg..CustomInterface..Forbidden`)

	// Forbidden embedded inside another: must be forbidden separately!
	myCustomStruct{}.AlsoForbidden()    //@ diag(re`myCustomStruct...AlsoForbidden.*forbidden by pattern.*myCustomStruct`)
	_ = myCustomStruct{}.ForbiddenField //@ diag(re`myCustomStruct...ForbiddenField.*forbidden by pattern.*myCustomStruct`)

	// Forbidden method called via interface: must be forbidden separately!
	var ci2 myCustomInterface = somepkg.CustomType{}
	ci2.AlsoForbidden() //@ diag(re`ci2.AlsoForbidden.*forbidden by pattern.*myCustomInterface`)

	// Package name != import path.
	renamed.ForbiddenFunc()            //@ diag(re`renamed.Forbidden.* by pattern .*renamed..Forbidden`)
	renamed.Struct{}.ForbiddenMethod() //@ diag(re`renamed.Struct...ForbiddenMethod.* by pattern .*renamed.*Struct.*Forbidden`)

	// Builtin type.
	err := error(nil)
	err.Error() //@ diag(re`err\.Error.*forbidden by pattern.*\^error.*Error\$`)
}

func Bar() string {
	fmt := struct {
		Println string
	}{}
	return fmt.Println // not matched because it expands to `struct{Println string}.Println`
}
