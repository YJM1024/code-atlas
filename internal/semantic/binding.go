package semantic

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"
)

// Position offsets change when the files in a package change. Clone the
// syntax tree before rebasing. SkipObjectResolution produces an acyclic AST.
func rebase(v reflect.Value, offset int) reflect.Value {
	if v.Type() == reflect.TypeOf(token.NoPos) {
		if p := v.Int(); p != 0 {
			return reflect.ValueOf(token.Pos(p + int64(offset)))
		}
		return v
	}
	var w reflect.Value
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return v
		}
		if v.Kind() == reflect.Interface {
			return rebase(v.Elem(), offset)
		}
		w = reflect.New(v.Type().Elem())
		w.Elem().Set(rebase(v.Elem(), offset))
	case reflect.Struct:
		w = reflect.New(v.Type()).Elem()
		for j := 0; j < v.NumField(); j++ {
			w.Field(j).Set(rebase(v.Field(j), offset))
		}
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		w = reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for j := 0; j < v.Len(); j++ {
			w.Index(j).Set(rebase(v.Index(j), offset))
		}
	default:
		return v
	}
	return w
}

type place struct {
	name, file string
	line       int
}

type binder struct {
	*Index
	set          *token.FileSet
	info         types.Info
	namespace    string
	where        map[types.Object]place
	methods      map[string][]*types.Func
	embedded     []*types.Named
	aliases      map[string][]ast.Expr
	opaqueArrays map[types.Type]bool
	contexts     callContexts
	ambiguous    map[string]bool
	alternatives map[string][]place
	conditional  map[string]bool
	partial      bool
	invalid      []token.Pos
	work         int
	owner        string
}

func (i *Index) bind(repo, commit string, units []*Unit, partial bool) {
	startEdges := len(i.edges)
	scope := sha256.Sum256([]byte(repo + "\x00" + commit))
	b := &binder{
		Index: i, set: token.NewFileSet(), namespace: fmt.Sprintf("%x/%s", scope[:6], units[0].tree.Name.Name),
		where: map[types.Object]place{}, methods: map[string][]*types.Func{}, ambiguous: map[string]bool{}, partial: partial,
	}
	b.alternatives = map[string][]place{}
	b.conditional = map[string]bool{}
	b.aliases = map[string][]ast.Expr{}
	b.opaqueArrays = map[types.Type]bool{}
	var files []*ast.File
	lengths := map[[sha256.Size]byte]int{}
	for _, u := range units {
		b.conditional[u.file] = u.conditional
		tf := b.set.AddFile(u.file, -1, u.size)
		tf.SetLines(u.lines)
		f := rebase(reflect.ValueOf(u.tree), tf.Base()-1).Interface().(*ast.File)
		u.restoreShapes(f, tf.Base()-1, lengths)
		files = append(files, f)
	}
	b.info = types.Info{
		Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
		Implicits: map[ast.Node]types.Object{},
	}
	// No importer: no filesystem, toolchain or dependency resolution. An
	// import or missing type is never replaced by a same-named local function.
	config := types.Config{Error: func(err error) {
		if e, ok := err.(types.Error); ok {
			b.invalid = append(b.invalid, e.Pos)
		}
	}}
	_, _ = config.Check("local", b.set, files, &b.info)
	slices.Sort(b.invalid)
	seen := map[string]bool{}
	for _, f := range files {
		// go/types can omit a duplicate declaration from Defs. Preserve the
		// ambiguity using the syntax even if only the first object survived.
		for _, decl := range f.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
				for _, spec := range gen.Specs {
					ts := spec.(*ast.TypeSpec)
					if ts.Assign.IsValid() {
						b.aliases[ts.Name.Name] = append(b.aliases[ts.Name.Name], ts.Type)
					}
				}
			}
			d, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			key := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recv := d.Recv.List[0].Type
				if ptr, ok := recv.(*ast.StarExpr); ok {
					recv = ptr.X
				}
				if id, ok := uninst(recv).(*ast.Ident); ok {
					key = id.Name + "." + key
				}
			}
			if seen[key] || b.invalidAt(d.Type) || b.invalidAt(d.Name) || d.Recv != nil && b.invalidAt(d.Recv) {
				b.ambiguous[key] = true
			}
			seen[key] = true
			declaration := b.at(b.namespace+"."+key, d.Name.Pos())
			b.alternatives[key] = append(b.alternatives[key], declaration)
			if b.info.Defs[d.Name] == nil {
				b.add("declare", declaration, declaration, "candidate")
				b.symbols++
			}
		}
		ast.Inspect(f, func(node ast.Node) bool {
			if arr, ok := node.(*ast.ArrayType); ok && arr.Len != nil {
				lit, direct := ast.Unparen(arr.Len).(*ast.BasicLit)
				if !direct || lit.Kind != token.INT || lit.Value == "1" {
					b.opaqueArrays[b.info.TypeOf(arr)] = true
				}
			}
			// All case-local variables in a type switch have the same Obj.Pos
			// (the switch guard), but separate declaration scopes.
			if clause, ok := node.(*ast.CaseClause); ok {
				if obj := b.info.Implicits[clause]; obj != nil && obj.Name() != "_" {
					p := b.at(b.namespace+"."+obj.Name(), clause.Pos())
					b.where[obj] = p
					b.symbols++
					b.add("declare", p, p, b.status())
				}
			}
			id, ok := node.(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			obj := b.info.Defs[id]
			if obj == nil || !obj.Pos().IsValid() {
				return true
			}
			b.symbols++
			p := b.object(obj)
			b.add("declare", p, p, b.status())
			if typ, ok := obj.(*types.TypeName); ok && !typ.IsAlias() {
				if named, ok := typ.Type().(*types.Named); ok && hasEmbeddedField(named) {
					b.embedded = append(b.embedded, named)
				}
			}
			if fn, ok := obj.(*types.Func); ok {
				if concrete(fn) {
					b.methods[fn.Name()] = append(b.methods[fn.Name()], fn)
				}
			}
			return true
		})
	}
	// InitOrder groups multi-result initializers by RHS and omits declarations
	// without a value. Each expression is walked once, including blank sinks.
	for _, init := range b.info.InitOrder {
		if len(b.edges) >= maxEdges || b.work > 100000 {
			b.Truncated = true
			break
		}
		owner := b.at(b.namespace+".init", init.Rhs.Pos())
		for _, v := range init.Lhs {
			if v.Name() != "_" {
				owner = b.object(v)
				break
			}
		}
		b.owner = owner.name
		fl := flow{binder: b, fn: owner, env: map[types.Object]place{}}
		for j, value := range fl.values([]ast.Expr{init.Rhs}, len(init.Lhs)) {
			if j < len(init.Lhs) && init.Lhs[j].Name() != "_" {
				b.add("assign", value, b.object(init.Lhs[j]), fl.state())
			}
		}
	}
	for _, f := range files {
		for _, decl := range f.Decls {
			d, ok := decl.(*ast.FuncDecl)
			if !ok || d.Body == nil {
				continue
			}
			fn, ok := b.info.Defs[d.Name].(*types.Func)
			if !ok {
				continue
			}
			fl := flow{binder: b, fn: b.object(fn), sig: fn.Type().(*types.Signature), env: map[types.Object]place{}}
			b.owner = fl.fn.name
			fl.block(d.Body.List)
		}
	}
	b.linkCalls(startEdges)
}
func (b *binder) status() string {
	if b.partial {
		return "candidate"
	}
	return "resolved"
}
func (b *binder) add(kind string, a, z place, status string) {
	if len(b.edges) >= maxEdges {
		b.Truncated = true
		return
	}
	if a.name == "" || z.name == "" {
		return
	}
	if status == "resolved" && (b.conditional[a.file] || b.conditional[z.file] || strings.Contains(a.name, "#alternative.")) {
		status = "candidate"
	}
	b.owners = append(b.owners, b.owner)
	b.edges = append(b.edges, Edge{Kind: kind, From: a.name, To: z.name, File: a.file, TargetFile: z.file, Line: a.line, TargetLine: z.line, Status: status})
}
func (b *binder) at(name string, pos token.Pos) place {
	p := b.set.PositionFor(pos, false)
	return place{fmt.Sprintf("%s@%s:%d:%d", name, p.Filename, p.Line, p.Column), p.Filename, p.Line}
}
func receiver(fn *types.Func) types.Type {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return nil
	}
	t := sig.Recv().Type()
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}
func concrete(fn *types.Func) bool {
	t := receiver(fn)
	if t == nil {
		return false
	}
	_, ok := t.(*types.Named)
	return ok && !types.IsInterface(t)
}
func funcName(fn *types.Func) string {
	if n, ok := receiver(fn).(*types.Named); ok {
		return n.Obj().Name() + "." + fn.Name()
	}
	return fn.Name()
}
func (b *binder) object(obj types.Object) place {
	if obj == nil || !obj.Pos().IsValid() {
		return place{}
	}
	if p, ok := b.where[obj]; ok {
		return p
	}
	name := obj.Name()
	if fn, ok := obj.(*types.Func); ok {
		name = funcName(fn)
	}
	p := b.at(b.namespace+"."+name, obj.Pos())
	b.where[obj] = p
	return p
}
func (b *binder) invalidAt(n ast.Node) bool {
	j, _ := slices.BinarySearch(b.invalid, n.Pos())
	return j < len(b.invalid) && b.invalid[j] < n.End()
}
func uninst(e ast.Expr) ast.Expr {
	for {
		switch x := e.(type) {
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		default:
			return e
		}
	}
}

type target struct {
	fn     *types.Func
	site   place
	status string
}

// Resolve statically selected concrete methods. An interface method is a
// contract, never proof that one particular implementation was dispatched.
func (b *binder) resolve(c *ast.CallExpr) ([]target, string, bool) {
	var obj types.Object
	var sel *types.Selection
	var name string
	switch fun := uninst(c.Fun).(type) {
	case *ast.Ident:
		obj = b.info.ObjectOf(fun)
		name = fun.Name
	case *ast.SelectorExpr:
		sel = b.info.Selections[fun]
		obj = b.info.ObjectOf(fun.Sel)
		name = fun.Sel.Name
	default:
		return nil, "dynamic", false
	}
	if _, ok := obj.(*types.Builtin); ok {
		return nil, name, false
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil, name, false
	}
	fn = fn.Origin()
	methodExpr := sel != nil && sel.Kind() == types.MethodExpr
	if sel != nil && types.IsInterface(sel.Recv()) {
		iface, ok := sel.Recv().Underlying().(*types.Interface)
		if !ok {
			return nil, name, methodExpr
		}
		return b.interfaceTargets(fn, iface), name, methodExpr
	}
	if receiver(fn) != nil && !concrete(fn) {
		return nil, name, methodExpr
	}
	status := b.status()
	conditional, variants := b.receiverVariants(sel, fn)
	if conditional || b.ambiguous[funcName(fn)] || b.invalidAt(c) || sel == nil && receiver(fn) != nil || b.opaqueCall(c) {
		status = "candidate"
	}
	out := []target{{fn: fn, status: status}}
	out = append(out, variants...)
	for _, decl := range b.alternatives[funcName(fn)] {
		if len(out) >= 32 {
			b.Truncated = true
			break
		}
		if decl != b.object(fn) {
			out = append(out, target{site: decl, status: "candidate"})
		}
	}
	return out, name, methodExpr
}

// Omit raw argument text even for unresolved expressions.
func (b *binder) unknown(name string, pos token.Pos) place {
	return b.at("?."+strings.TrimSpace(name), pos)
}
