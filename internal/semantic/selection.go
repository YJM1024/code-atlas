package semantic

import (
	"go/ast"
	"go/types"
)

func hasEmbeddedField(t *types.Named) bool {
	s, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < s.NumFields(); i++ {
		if s.Field(i).Embedded() {
			return true
		}
	}
	return false
}

// An enclosing type can supply the rest of the interface contract even
// when the type declaring this particular method doesn't implement it.
func (b *binder) interfaceTargets(method *types.Func, iface *types.Interface) []target {
	var out []target
	seen := map[*types.Func]bool{}
	consider := func(t types.Type) bool {
		b.work++
		if b.work > 50000 || len(out) >= 32 {
			b.Truncated = true
			return false
		}
		ptr := types.NewPointer(t)
		if !types.Implements(ptr, iface) && !types.Implements(t, iface) {
			return true
		}
		obj, _, _ := types.LookupFieldOrMethod(ptr, false, method.Pkg(), method.Name())
		if fn, ok := obj.(*types.Func); ok && concrete(fn.Origin()) && !seen[fn.Origin()] {
			fn = fn.Origin()
			out = append(out, target{fn: fn, status: "candidate"})
			seen[fn] = true
		}
		return true
	}
	for _, candidate := range b.methods[method.Name()] {
		if !consider(receiver(candidate)) {
			return out
		}
	}
	for _, t := range b.embedded {
		if !consider(t) {
			break
		}
	}
	return out
}

func (b *binder) aliasMethod(pkg *types.Package, rhs ast.Expr, fn *types.Func) *types.Func {
	typ := b.info.TypeOf(rhs)
	if typ == nil {
		// A duplicate declaration may have been skipped by the checker.
		// Resolve a local named RHS only, never guess from a selector name.
		base := uninst(rhs)
		if ptr, ok := base.(*ast.StarExpr); ok {
			base = uninst(ptr.X)
		}
		id, ok := base.(*ast.Ident)
		if !ok {
			return nil
		}
		other, ok := pkg.Scope().Lookup(id.Name).(*types.TypeName)
		if !ok {
			return nil
		}
		typ = other.Type()
	}
	m, _, _ := types.LookupFieldOrMethod(typ, true, fn.Pkg(), fn.Name())
	if alt, ok := m.(*types.Func); ok && concrete(alt.Origin()) {
		return alt.Origin()
	}
	return nil
}

// go/types checks one package and may choose the first of several mutually
// exclusive aliases. Follow the selected receiver and its embedded fields,
// so a conditional alias does not downgrade unrelated concrete calls.
func (b *binder) receiverVariants(sel *types.Selection, fn *types.Func) (bool, []target) {
	if sel == nil {
		return false, nil
	}
	t, path := sel.Recv(), sel.Index()
	var out []target
	seen := map[*types.Func]bool{fn: true}
	conditional := false
	for depth := 0; depth < 192; depth++ {
		switch v := t.(type) {
		case *types.Pointer:
			t = v.Elem()
		case *types.Alias:
			obj := v.Obj()
			t = v.Rhs()
			pkg := obj.Pkg()
			options := b.aliases[obj.Name()]
			if pkg == nil || obj.Parent() != pkg.Scope() || len(options) < 2 && !b.conditional[b.object(obj).file] {
				continue
			}
			conditional = true
			for _, rhs := range options {
				b.work++
				if len(out) >= 31 || b.work > 50000 {
					b.Truncated = true
					return true, out
				}
				if alt := b.aliasMethod(pkg, rhs, fn); alt != nil && !seen[alt] {
					seen[alt] = true
					out = append(out, target{fn: alt, status: "candidate"})
				}
			}
		case *types.Named:
			conditional = conditional || b.conditional[b.object(v.Obj()).file]
			t = v.Underlying()
		case *types.Struct:
			if len(path) <= 1 || path[0] >= v.NumFields() {
				return conditional, out
			}
			t, path = v.Field(path[0]).Type(), path[1:]
		default:
			return conditional, out
		}
	}
	b.Truncated = true
	return true, out
}

// A non-literal array bound may depend on an erased constant. Equality of
// the checked placeholder types is insufficient to prove assignability.
func (b *binder) opaqueCall(c *ast.CallExpr) bool {
	if len(b.opaqueArrays) == 0 {
		return false
	}
	seen := map[types.Type]bool{}
	var opaque func(types.Type) bool
	opaque = func(t types.Type) bool {
		if t == nil || seen[t] {
			return false
		}
		seen[t] = true
		if len(seen) > 256 {
			b.Truncated = true
			return true
		}
		if b.opaqueArrays[t] {
			return true
		}
		switch v := t.(type) {
		case *types.Named, *types.Alias:
			return opaque(t.Underlying())
		case *types.Map:
			return opaque(v.Key()) || opaque(v.Elem())
		case interface{ Elem() types.Type }:
			return opaque(v.Elem())
		case *types.Tuple:
			for i := 0; i < v.Len(); i++ {
				if opaque(v.At(i).Type()) {
					return true
				}
			}
		case *types.Struct:
			for i := 0; i < v.NumFields(); i++ {
				if opaque(v.Field(i).Type()) {
					return true
				}
			}
		case *types.Signature:
			return opaque(v.Params()) || opaque(v.Results())
		}
		return false
	}
	if opaque(b.info.TypeOf(c.Fun)) {
		return true
	}
	for _, arg := range c.Args {
		if opaque(b.info.TypeOf(arg)) {
			return true
		}
	}
	return false
}
