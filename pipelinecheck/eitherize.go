package pipelinecheck

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"
)

// tryCatchErrorName is the fp-go effect constructor inspected by
// the TryCatch rules.
const tryCatchErrorName = "TryCatchError"

// checkNoEitherizableTryCatch flags an IOE.TryCatchError callback
// whose whole body returns a single standard-library call, such as
// os.OpenFile(path, flags, mode). IOE.EitherizeN wraps that call
// directly, so the callback adds a closure with no extra work.
func checkNoEitherizableTryCatch(
	fset *token.FileSet,
	f *ast.File,
	aliases map[string]bool,
	allow string,
) []Violation {
	stdlib := stdlibAliases(f)
	if len(stdlib) == 0 {
		return nil
	}
	var violations []Violation
	reported := make(map[string]bool)
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel := pipeSelector(call.Fun)
		if sel == nil || sel.Sel.Name != tryCatchErrorName ||
			!isFunctionAlias(sel.X, aliases) {
			return true
		}
		callback := tryCatchCallback(call)
		if callback == nil {
			return true
		}
		wrapped := soleStdlibCall(callback.Body, stdlib)
		if wrapped == nil {
			return true
		}
		fnName := enclosingFuncName(f, call.Pos())
		if exemptionFor(
			&violations,
			fset,
			f,
			fnName,
			allow,
			reported,
		) == exempt {
			return true
		}
		violations = append(violations, Violation{
			Position: fset.Position(wrapped.Pos()),
			Function: fnName,
			Message:  eitherizableMessage(wrapped),
		})
		return true
	})
	return violations
}

// soleStdlibCall returns the call of a callback whose whole body is
// one return of a package-qualified standard-library call.
func soleStdlibCall(
	body *ast.BlockStmt,
	stdlib map[string]bool,
) *ast.CallExpr {
	if body == nil || len(body.List) != 1 {
		return nil
	}
	ret, ok := body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return nil
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if !stdlib[selectorAlias(sel.X)] {
		return nil
	}
	return call
}

// eitherizableMessage names the call and the arity of the wrapper
// that replaces the callback.
func eitherizableMessage(call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	return fmt.Sprintf(
		"IOE.TryCatchError wraps the single standard library call "+
			"%s.%s — use IOE.Eitherize%d(%s.%s) in a package var "+
			"and bind the fixed arguments with F.Bind*",
		selectorAlias(sel.X),
		sel.Sel.Name,
		len(call.Args),
		selectorAlias(sel.X),
		sel.Sel.Name,
	)
}

// stdlibAliases returns the file aliases of every standard-library
// import. A path whose first element holds a dot names a module
// outside the standard library.
func stdlibAliases(f *ast.File) map[string]bool {
	aliases := make(map[string]bool)
	for _, imp := range f.Imports {
		path := strings.Trim(imp.Path.Value, `"`)
		if !isStdlibPath(path) {
			continue
		}
		if imp.Name == nil {
			aliases[filepath.Base(path)] = true
			continue
		}
		if imp.Name.Name == "_" || imp.Name.Name == "." {
			continue
		}
		aliases[imp.Name.Name] = true
	}
	return aliases
}

func isStdlibPath(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return first != "" && !strings.Contains(first, ".")
}
