package fpmath

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Doc:  "reject standard-library transcendentals (math.Log, math.Exp, math.Sin, ...) outside tests: they are per-arch assembly or fusion-prone, use internal/fp",
	Name: "fpmath",
	Run:  run,
}

var bannedCmplx = map[string]bool{
	"Abs":   true,
	"Acos":  true,
	"Acosh": true,
	"Asin":  true,
	"Asinh": true,
	"Atan":  true,
	"Atanh": true,
	"Cos":   true,
	"Cosh":  true,
	"Cot":   true,
	"Exp":   true,
	"Log":   true,
	"Log10": true,
	"Phase": true,
	"Polar": true,
	"Pow":   true,
	"Rect":  true,
	"Sin":   true,
	"Sinh":  true,
	"Sqrt":  true,
	"Tan":   true,
	"Tanh":  true,
}

var banned = map[string]bool{
	"Acos":    true,
	"Acosh":   true,
	"Asin":    true,
	"Asinh":   true,
	"Atan":    true,
	"Atan2":   true,
	"Atanh":   true,
	"Cbrt":    true,
	"Cos":     true,
	"Cosh":    true,
	"Erf":     true,
	"Erfc":    true,
	"Erfcinv": true,
	"Erfinv":  true,
	"Exp":     true,
	"Exp2":    true,
	"Expm1":   true,
	"Gamma":   true,
	"Hypot":   true,
	"J0":      true,
	"J1":      true,
	"Jn":      true,
	"Lgamma":  true,
	"Log":     true,
	"Log10":   true,
	"Log1p":   true,
	"Log2":    true,
	"Pow":     true,
	"Pow10":   true,
	"Sin":     true,
	"Sincos":  true,
	"Sinh":    true,
	"Tan":     true,
	"Tanh":    true,
	"Y0":      true,
	"Y1":      true,
	"Yn":      true,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, ok := pass.TypesInfo.Uses[id].(*types.Func)
			if !ok || fn.Pkg() == nil || fn.Signature().Recv() != nil {
				return true
			}
			if pkg := fn.Pkg().Path(); pkg == "math" && banned[fn.Name()] || pkg == "math/cmplx" && bannedCmplx[fn.Name()] {
				pass.Reportf(id.Pos(), "%s.%s is not bit-identical across platforms: use internal/fp or an embedded Apple-libm table", fn.Pkg().Name(), fn.Name())
			}
			return true
		})
	}
	return nil, nil
}
