package main

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// ZeroExitAnalyzer forbids direct os.Exit calls from the main function of
// a main package; early exits bypass deferred cleanup.
var ZeroExitAnalyzer = &analysis.Analyzer{
	Name:     "zeroexitcheck",
	Doc:      "check for using os.Exit in main",
	Run:      run,
	Requires: []*analysis.Analyzer{inspect.Analyzer},
}

func run(pass *analysis.Pass) (any, error) {
	if pass.Pkg.Name() != "main" {
		return nil, nil
	}
	if strings.HasSuffix(pass.Pkg.Path(), ".test") {
		return nil, nil
	}

	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
	}

	inspect.Preorder(nodeFilter, func(n ast.Node) {
		fd, ok := n.(*ast.FuncDecl)
		if !ok || fd.Recv != nil || fd.Name.Name != "main" {
			return
		}

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			// (os.Exit)(1) -> os.Exit
			fun := ast.Unparen(call.Fun)

			var obj types.Object
			switch e := fun.(type) {
			// dot-import
			case *ast.Ident:
				obj = pass.TypesInfo.Uses[e]
			// os.Exit(1)
			case *ast.SelectorExpr:
				obj = pass.TypesInfo.Uses[e.Sel]
			default:
				return true
			}

			fn, ok := obj.(*types.Func)
			if !ok {
				return true
			}

			if fn.Pkg() != nil && fn.Pkg().Path() == "os" && fn.Name() == "Exit" {
				pass.Reportf(call.Pos(), "os.Exit call in main function is forbidden")
			}
			return true
		})
	})
	return nil, nil
}
