// A self-contained, read-only go/types probe. This program only parses the fixture.
package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"runtime"
)

const snippet = `package trial
type Live struct{}
type TestDouble struct{}
func (Live) Authorize(int){}
func (TestDouble) Authorize(int){}
type Gateway interface{ Authorize(int) }
type Wrapper struct{Live}
func buy(a Live, b TestDouble, g Gateway, w Wrapper, x int) {
 a.Authorize(x)
 b.Authorize(x)
 g.Authorize(x)
 if false { a.Authorize(x) }
 w.Authorize(x)
 saved:=a.Authorize
 saved(x)
}`

type site struct {
	Line                        int
	Form, Receiver, Declaration string
	Index                       []int
}

func main() {
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "trial.go", snippet, 0)
	if err != nil {
		panic(err)
	}
	info := types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Types: map[ast.Expr]types.TypeAndValue{}}
	var cfg types.Config
	if _, err = cfg.Check("trial", fs, []*ast.File{file}, &info); err != nil {
		panic(err)
	}
	var sites []site
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		r := site{Line: fs.Position(call.Pos()).Line}
		if s, ok := call.Fun.(*ast.SelectorExpr); ok {
			r.Form = s.Sel.Name
			sel := info.Selections[s]
			r.Receiver = sel.Recv().String()
			r.Declaration = sel.Obj().(*types.Func).FullName()
			r.Index = sel.Index()
		} else {
			r.Form = fmt.Sprintf("%T", call.Fun)
			r.Receiver = info.TypeOf(call.Fun).String()
		}
		sites = append(sites, r)
		return true
	})
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err = enc.Encode(map[string]any{"go": runtime.Version(), "sites": sites}); err != nil {
		panic(err)
	}
}
