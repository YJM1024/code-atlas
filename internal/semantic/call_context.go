package semantic

import (
	"go/types"
	"strconv"
)

// Each invocation emits contiguous receiver/argument/result edges. Keep the
// boundary separate from the declaration and its shared lexical references.
type callBoundary struct {
	first, end int
	target     string
}

type callContexts []callBoundary

func packageObject(obj types.Object) bool {
	return obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope()
}

// Identify declarations by go/types scope and the exact node for that
// declaration. Prefixes would also match a function's local result slots,
// and identifier spelling alone would collapse shadows.
type sharedNodes map[string]bool

func (b *binder) sharedDeclarations() sharedNodes {
	shared := make(sharedNodes)
	for obj, p := range b.where {
		_, imported := obj.(*types.PkgName)
		v, variable := obj.(*types.Var)
		if packageObject(obj) || imported || variable && v.IsField() {
			shared[p.name] = true
		}
	}
	return shared
}

// linkCalls runs after the package has been bound, including forward calls.
// A single caller can use the original formal and result nodes. With multiple
// callers, sharing either end would make an argument at one site reach every
// other site's result. Instantiate only the affected local flow graphs. Nested
// calls need the parent context too, even if they have just one lexical site.
func (b *binder) linkCalls(start int) {
	counts := make(map[string]int)
	boundaries := make(map[int]callBoundary)
	needed := false
	for _, call := range b.contexts {
		boundaries[call.first] = call
		counts[call.target]++
		if counts[call.target] > 1 || b.owners[call.first] == call.target {
			needed = true
		}
	}
	if !needed {
		return
	}
	shared := b.sharedDeclarations()
	bodies := make(map[string][]int)
	for i := start; i < len(b.edges); i++ {
		owner := b.owners[i]
		if counts[owner] == 0 {
			continue
		}
		switch b.edges[i].Kind {
		case "call", "invoke", "declare", "use", "definition", "field":
			// These describe the source, not value or control transfer.
			continue
		}
		bodies[owner] = append(bodies[owner], i)
	}
	// Keep the templates unchanged until all instantiations have been
	// generated. The index is immutable after Build.
	active := make(map[string]bool)
	var instantiate func(string, string, string, int)
	instantiate = func(target, owner, ctx string, depth int) {
		if active[target] || depth >= 12 {
			// A truncated instance stays isolated. Never fall back to shared
			// nodes when the remainder cannot be materialized.
			b.Truncated = true
			return
		}
		active[target] = true
		defer delete(active, target)
		end := -1
		child := ""
		for _, i := range bodies[target] {
			if len(b.edges) >= maxEdges || b.work >= 100000 {
				b.Truncated = true
				return
			}
			b.work++
			if call, ok := boundaries[i]; ok {
				end = call.end
				child = ctx + "." + strconv.Itoa(i)
				instantiate(call.target, owner, child, depth+1)
				if len(b.edges) >= maxEdges {
					b.Truncated = true
					return
				}
			}
			e := b.edges[i]
			if i < end {
				shared.contextualize(&e, ctx, child)
			} else {
				shared.contextualize(&e, ctx, ctx)
			}
			b.edges = append(b.edges, e)
			b.owners = append(b.owners, owner)
		}
	}
	for _, call := range b.contexts {
		owner := b.owners[call.first]
		if counts[call.target] > 1 || owner == call.target {
			instantiate(call.target, owner, contextID(call.first), 0)
		}
	}
	for _, call := range b.contexts {
		if counts[call.target] > 1 || b.owners[call.first] == call.target {
			ctx := contextID(call.first)
			for i := call.first; i < call.end; i++ {
				shared.contextualize(&b.edges[i], "", ctx)
			}
		}
	}
}

func contextID(first int) string { return "#ctx" + strconv.Itoa(first) }

func (shared sharedNodes) contextualize(e *Edge, caller, callee string) {
	if e.Kind == "result" {
		caller, callee = callee, caller
	}
	if !shared[e.From] {
		e.From += caller
	}
	if !shared[e.To] {
		e.To += callee
	}
}
