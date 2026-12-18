package semantic

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
)

type flow struct {
	*binder
	fn        place
	sig       *types.Signature
	env       map[types.Object]place
	guard     place
	uncertain bool
}

func (f *flow) mark(kind string, p token.Pos) place {
	return f.at(f.fn.name+"#"+kind, p)
}
func (f *flow) here(loc place, p token.Pos) place {
	a := f.set.PositionFor(p, false)
	return place{loc.name, a.Filename, a.Line}
}
func (f *flow) state() string {
	if f.uncertain {
		return "candidate"
	}
	return f.status()
}
func (f *flow) control(dst place) {
	if f.guard.name != "" {
		f.add("control", f.guard, dst, f.state())
	}
}
func (f *flow) read(obj types.Object) place {
	if u, ok := f.env[obj]; ok {
		return u
	}
	return f.object(obj)
}
func slot(fn place, k string, i int) place {
	fn.name += fmt.Sprintf("#%s%d", k, i)
	return fn
}
func (f *flow) expr(e ast.Expr) place {
	if e == nil {
		return place{}
	}
	v := f.mark("expression", e.Pos())
	operand := func(child ast.Expr) { f.add("operand", f.expr(child), v, f.state()) }
	switch x := e.(type) {
	case *ast.Ident:
		obj := f.info.ObjectOf(x)
		p := f.read(obj)
		if p.name != "" {
			f.add("use", f.mark("reference", x.Pos()), p, f.state())
			return p
		}
		if obj == nil {
			f.add("use", v, f.unknown(x.Name, x.Pos()), "unresolved")
		}
		return v
	case *ast.ParenExpr:
		return f.expr(x.X)
	case *ast.BasicLit:
		return f.mark("literal", x.Pos())
	case *ast.CallExpr:
		return f.call(x, 1)[0]
	case *ast.BinaryExpr:
		operand(x.X)
		if x.Op == token.LAND || x.Op == token.LOR {
			arm := f.mark("shortCircuit."+x.Op.String(), x.OpPos)
			f.control(arm)
			f.add("condition", arm, v, f.state())
			prior := f.guard
			f.guard = arm
			operand(x.Y)
			f.guard = prior
		} else {
			operand(x.Y)
		}
	case *ast.UnaryExpr:
		operand(x.X)
	case *ast.StarExpr:
		operand(x.X)
	case *ast.SelectorExpr:
		operand(x.X)
		if obj := f.info.ObjectOf(x.Sel); obj != nil {
			f.add("field", v, f.object(obj), f.state())
		} else {
			f.add("field", v, f.unknown(x.Sel.Name, x.Sel.Pos()), "unresolved")
		}
	case *ast.IndexExpr:
		operand(x.X)
		operand(x.Index)
	case *ast.SliceExpr:
		operand(x.X)
		operand(x.Low)
		operand(x.High)
		operand(x.Max)
	case *ast.TypeAssertExpr:
		operand(x.X)
	case *ast.KeyValueExpr:
		operand(x.Key)
		operand(x.Value)
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			operand(elt)
		}
	case *ast.FuncLit:
		// A closure can see the enclosing invocation's local definitions.
		// Its execution time and subsequent writes are unknown. Keep the
		// captured input provisional and its return scope separate.
		if sig, ok := f.info.TypeOf(x).(*types.Signature); ok {
			f.work += len(f.env)
			if f.work > 100000 {
				f.Truncated = true
				return v
			}
			captured := make(map[types.Object]place)
			for obj, p := range f.env {
				if !packageObject(obj) {
					captured[obj] = p
				}
			}
			child := flow{binder: f.binder, fn: f.mark("closure", x.Pos()), sig: sig, env: captured, uncertain: true}
			child.block(x.Body.List)
		}
	}
	return v
}

func (f *flow) call(c *ast.CallExpr, n int) []place {
	if tv, ok := f.info.Types[c.Fun]; ok && tv.IsType() {
		v := f.mark("convert", c.Pos())
		for _, x := range c.Args {
			f.add("convert", f.expr(x), v, f.state())
		}
		return []place{v}
	}
	callee, name, methodExpr := f.resolve(c)
	site := f.mark("call", c.Lparen)
	f.control(site)
	var recv place
	if sel, ok := uninst(c.Fun).(*ast.SelectorExpr); ok && !methodExpr {
		recv = f.expr(sel.X)
	}
	if _, ok := ast.Unparen(c.Fun).(*ast.FuncLit); ok {
		f.expr(c.Fun)
	}
	width := len(c.Args)
	if len(c.Args) == 1 {
		if tuple, ok := f.info.TypeOf(ast.Unparen(c.Args[0])).(*types.Tuple); ok {
			width = tuple.Len()
		}
	}
	args := f.values(c.Args, width)
	if methodExpr && len(args) > 0 {
		recv, args = args[0], args[1:]
	}
	if len(callee) == 0 {
		kind := "call"
		if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok {
			if _, ok := f.info.ObjectOf(id).(*types.Builtin); ok {
				kind = "builtin"
				if name == "panic" {
					kind = "panic"
				}
				f.add(kind, f.here(f.fn, c.Pos()), site, f.state())
			}
		}
		if kind == "call" {
			f.add("call", f.here(f.fn, c.Pos()), place{name: "?." + name}, "unresolved")
		}
		for _, arg := range args {
			f.add("input", arg, site, f.state())
		}
	}
	values := make([]place, n)
	for j := range values {
		values[j] = slot(site, "value", j)
	}
	for _, binding := range callee {
		fn, status := binding.fn, binding.status
		if f.uncertain && status == "resolved" {
			status = "candidate"
		}
		if fn == nil {
			f.add("call", f.here(f.fn, c.Pos()), binding.site, "candidate")
			continue
		}
		target := f.object(fn)
		sig := fn.Type().(*types.Signature)
		f.add("call", f.here(f.fn, c.Pos()), target, status)
		f.add("invoke", site, target, status)
		first := len(f.edges)
		if sig.Recv() != nil {
			f.add("receiver", f.here(recv, c.Pos()), f.object(sig.Recv()), status)
		}
		params := sig.Params()
		for j, arg := range args {
			k := j
			if k >= params.Len() && sig.Variadic() {
				k = params.Len() - 1
			}
			if k < 0 || k >= params.Len() {
				break
			}
			p := f.object(params.At(k))
			if p.name == "" || params.At(k).Name() == "" {
				p = slot(target, "param", k)
			}
			f.add("argument", f.here(arg, c.Pos()), p, status)
		}
		for j, v := range values {
			if j >= sig.Results().Len() {
				break
			}
			f.add("result", slot(target, "result", j), v, status)
		}
		if first < len(f.edges) {
			f.contexts = append(f.contexts, callBoundary{first, len(f.edges), target.name})
		}
	}
	return values
}
func (f *flow) values(list []ast.Expr, count int) []place {
	if len(list) == 1 && count > 1 {
		if call, ok := ast.Unparen(list[0]).(*ast.CallExpr); ok {
			if count > 256 {
				f.Truncated = true
			}
			return f.call(call, min(count, 256))
		}
	}
	out := make([]place, 0, len(list))
	for _, expr := range list {
		out = append(out, f.expr(expr))
	}
	return out
}
func (f *flow) write(lhs ast.Expr, rhs place, kind string) {
	if id, ok := ast.Unparen(lhs).(*ast.Ident); ok {
		if id.Name == "_" {
			return
		}
		obj := f.info.ObjectOf(id)
		dst := f.mark(id.Name, id.Pos())
		f.control(dst)
		if obj == nil {
			f.add(kind, rhs, dst, "unresolved")
			return
		}
		f.add("definition", dst, f.object(obj), f.state())
		f.add(kind, rhs, dst, f.state())
		if packageObject(obj) {
			// The store targets a shared cell, but a following local read
			// still refers to this invocation's particular definition.
			f.add("assign", dst, f.object(obj), f.state())
		}
		f.env[obj] = dst
		return
	}
	f.add("write", rhs, f.expr(lhs), "candidate")
}
func (f *flow) block(stmts []ast.Stmt) bool {
	for _, stmt := range stmts {
		if len(f.edges) >= maxEdges || f.work > 100000 {
			f.Truncated = true
			return false
		}
		if f.stmt(stmt) {
			return true
		}
	}
	return false
}
func (f *flow) stmt(st ast.Stmt) bool {
	switch x := st.(type) {
	case *ast.BlockStmt:
		return f.block(x.List)
	case *ast.IfStmt:
		f.stmt(x.Init)
		cond := f.mark("if", x.If)
		f.control(cond)
		f.add("condition", f.here(f.expr(x.Cond), x.If), cond, f.state())
		return f.branch(cond, x.Body, x.Else)
	case *ast.ReturnStmt:
		site := f.mark("return", x.Pos())
		f.control(site)
		count := f.sig.Results().Len()
		values := f.values(x.Results, count)
		if len(x.Results) == 0 {
			for j := 0; j < count; j++ {
				values = append(values, f.read(f.sig.Results().At(j)))
			}
		}
		if len(values) == 0 {
			f.add("return", f.here(f.fn, x.Pos()), site, f.state())
		}
		for j, v := range values {
			dest := slot(site, "value", j)
			f.add("return", f.here(v, x.Pos()), dest, f.state())
			f.add("exit", dest, slot(f.fn, "result", j), f.state())
			f.control(dest)
		}
		return true
	case *ast.AssignStmt:
		rhs := f.values(x.Rhs, len(x.Lhs))
		for j, lhs := range x.Lhs {
			var val place
			if j < len(rhs) {
				val = rhs[j]
			}
			if x.Tok != token.ASSIGN && x.Tok != token.DEFINE {
				dest := f.mark("update", x.TokPos)
				f.add("operand", f.expr(lhs), dest, f.state())
				f.add("operand", val, dest, f.state())
				val = dest
			}
			f.write(lhs, val, "assign")
		}
	case *ast.IncDecStmt:
		f.write(x.X, f.expr(x.X), "update")
	case *ast.DeclStmt:
		if gen, ok := x.Decl.(*ast.GenDecl); ok {
			for _, spec := range gen.Specs {
				if v, ok := spec.(*ast.ValueSpec); ok {
					rhs := f.values(v.Values, len(v.Names))
					for j, id := range v.Names {
						if j < len(rhs) {
							f.write(id, rhs[j], "assign")
						}
					}
				}
			}
		}
	case *ast.ExprStmt:
		f.expr(x.X)
		if c, ok := ast.Unparen(x.X).(*ast.CallExpr); ok {
			if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok && id.Name == "panic" {
				_, built := f.info.ObjectOf(id).(*types.Builtin)
				return built
			}
		}
	case *ast.GoStmt:
		f.add("async", f.here(f.fn, x.Pos()), f.expr(x.Call), "candidate")
	case *ast.DeferStmt:
		f.add("defer", f.here(f.fn, x.Pos()), f.expr(x.Call), "candidate")
	case *ast.SendStmt:
		f.add("send", f.expr(x.Value), f.expr(x.Chan), "candidate")
	case *ast.SwitchStmt:
		f.stmt(x.Init)
		return f.cases(x.Pos(), x.Tag, x.Body, false)
	case *ast.TypeSwitchStmt:
		f.stmt(x.Init)
		// The short declaration introduces a different implicit variable
		// in each clause. There is no outer assignment to that name.
		var tag ast.Expr
		switch guard := x.Assign.(type) {
		case *ast.AssignStmt:
			if len(guard.Rhs) == 1 {
				tag = guard.Rhs[0]
			}
		case *ast.ExprStmt:
			tag = guard.X
		}
		if assertion, ok := tag.(*ast.TypeAssertExpr); ok {
			tag = assertion.X
		}
		return f.cases(x.Pos(), tag, x.Body, false)
	case *ast.SelectStmt:
		return f.cases(x.Pos(), nil, x.Body, true)
	case *ast.ForStmt:
		f.stmt(x.Init)
		f.loop(x.Pos(), x.Cond, x.Body, x.Post)
	case *ast.RangeStmt:
		f.loop(x.Pos(), x.X, x.Body, nil)
	case *ast.BranchStmt:
		f.add("branch", f.here(f.fn, x.Pos()), f.mark(x.Tok.String(), x.Pos()), "candidate")
		f.Truncated = true
		f.uncertain = true
	case *ast.LabeledStmt:
		f.uncertain = true
		return f.stmt(x.Stmt)
	case nil, *ast.EmptyStmt:
	default:
		f.Truncated = true
		f.uncertain = true
	}
	return false
}

// Two live assignments after a join are alternatives with their own guard
// edges. Never let AST visitation order select an unconditional last writer.
func (f *flow) branch(cond place, yes, no ast.Stmt) bool {
	f.work += len(f.env) * 2
	if f.work > 100000 {
		f.Truncated = true
		return false
	}
	a, b := *f, *f
	a.env, b.env = maps.Clone(f.env), maps.Clone(f.env)
	a.guard, b.guard = cond, cond
	a.guard.name += "#true"
	b.guard.name += "#false"
	f.add("then", cond, a.guard, f.state())
	f.add("else", cond, b.guard, f.state())
	exitA, exitB := a.stmt(yes), b.stmt(no)
	switch {
	case exitA && exitB:
		return true
	case exitA:
		f.add("skip", cond, b.guard, f.state())
		*f = b
	case exitB:
		f.add("skip", cond, a.guard, f.state())
		*f = a
	default:
		f.join(cond, &a, &b)
	}
	return false
}
func (f *flow) join(cond place, a, b *flow) {
	keys := make([]types.Object, 0, len(a.env)+len(b.env))
	for key := range a.env {
		keys = append(keys, key)
	}
	for key := range b.env {
		if _, ok := a.env[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(x, y types.Object) int { return strings.Compare(f.object(x).name, f.object(y).name) })
	for _, obj := range keys {
		x, y := a.read(obj), b.read(obj)
		if x == y {
			continue
		}
		join := cond
		join.name += "#alternative." + f.object(obj).name
		f.add("choice.then", x, join, "candidate")
		f.add("choice.else", y, join, "candidate")
		f.env[obj] = join
	}
	f.uncertain = a.uncertain || b.uncertain
}
func (f *flow) loop(pos token.Pos, test ast.Expr, body *ast.BlockStmt, post ast.Stmt) {
	f.uncertain = true
	cond := f.mark("loop", pos)
	f.control(cond)
	f.add("condition", f.expr(test), cond, "candidate")
	statements := slices.Clone(body.List)
	if post != nil {
		statements = append(statements, post)
	}
	f.branch(cond, &ast.BlockStmt{List: statements}, nil)
}

// Each case starts from the same incoming definitions. Fallthrough, break
// and goto are marked incomplete by stmt and never imply a unique result.
func (f *flow) cases(pos token.Pos, tag ast.Expr, body *ast.BlockStmt, isSelect bool) bool {
	kind := "switch"
	if isSelect {
		kind = "select"
	}
	root := f.mark(kind, pos)
	f.control(root)
	value := f.expr(tag)
	f.add("condition", value, root, f.state())
	// A select without a ready case and without default blocks. Even
	// select {} has no edge to the following statement.
	exhaustive := isSelect
	var live *flow
	var survivors []place
	for _, clause := range body.List {
		f.work += len(f.env) + 1
		if live != nil {
			f.work += len(live.env)
		}
		if f.work > 100000 {
			f.Truncated = true
			return false
		}
		arm := *f
		arm.env = maps.Clone(f.env)
		arm.guard = f.mark("case", clause.Pos())
		f.add("case", root, arm.guard, f.state())
		var stmts []ast.Stmt
		switch c := clause.(type) {
		case *ast.CaseClause:
			exhaustive = exhaustive || len(c.List) == 0
			if obj := f.info.Implicits[c]; obj != nil {
				dst := f.object(obj)
				arm.control(dst)
				arm.add("assign", value, dst, arm.state())
			}
			for _, item := range c.List {
				arm.add("match", arm.expr(item), arm.guard, f.state())
			}
			stmts = c.Body
		case *ast.CommClause:
			exhaustive = exhaustive || c.Comm == nil
			arm.stmt(c.Comm)
			stmts = c.Body
		}
		if arm.block(stmts) {
			continue
		}
		survivors = append(survivors, arm.guard)
		if live == nil {
			live = &arm
		} else {
			live.join(arm.guard, live, &arm)
		}
	}
	if exhaustive && live == nil {
		return true
	}
	if !exhaustive {
		next := root
		next.name += "#unmatched"
		f.add("skip", root, next, f.state())
		if live == nil {
			f.guard = next
			return false
		}
		f.join(root, live, f)
		survivors = append(survivors, next)
	} else if live != nil {
		f.env = live.env
		f.uncertain = live.uncertain
	}
	if len(survivors) == 1 {
		f.guard = survivors[0]
	} else if len(survivors) > 1 {
		// Preserve the disjunction without making the first arm's guard
		// apply to every survivor, or discarding nested early exits.
		f.guard = root
		f.guard.name += "#resume"
		for _, arm := range survivors {
			f.add("control", arm, f.guard, "candidate")
		}
	}
	return false
}
