package intel

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestIncrementalMatchesCold(t *testing.T) {
	c := new(Cache)
	k := Scope{Env: "test", Repo: "sample", Policy: "full"}
	ctx := context.Background()
	check := func() error { return nil }
	a := Document{"a.go", "package p\nfunc Call(){ target() }"}
	b := Document{"b.go", "package p\nfunc target(){}"}
	d := Document{"c.go", "package p\nfunc Other(){ }"}
	before, err := c.Refresh(ctx, k, "one", []Document{a, b}, check)
	if err != nil || before.Stats.Parsed != 2 {
		t.Fatal(err)
	}
	for _, step := range []struct {
		commit          string
		docs            []Document
		reused, removed int
	}{
		{"two", []Document{a, b, d}, 2, 0},
		{"three", []Document{a, d}, 2, 1},
		{"four", []Document{a, {"c.go", "package p\nfunc target(){}"}}, 1, 0},
	} {
		now, e := c.Refresh(ctx, k, step.commit, step.docs, check)
		cold, e2 := new(Cache).Refresh(ctx, k, step.commit, step.docs, check)
		if e != nil || e2 != nil || now.Stats.Reused != step.reused || now.Stats.Removed != step.removed || !reflect.DeepEqual(now.Graph.Query(nil, 256), cold.Graph.Query(nil, 256)) {
			t.Fatalf("%s %+v", step.commit, now.Stats)
		}
		t.Logf("%s %+v", step.commit, now.Stats)
	}
	k.Policy = "narrow"
	snap, _ := c.Refresh(ctx, k, "four", []Document{a}, check)
	if snap.Stats.Reused != 0 {
		t.Fatal("scope bleed")
	}
	c.Clear()
	snap, _ = c.Refresh(ctx, k, "four", []Document{a}, check)
	if snap.Stats.Reused != 0 {
		t.Fatal("revoked cache reused")
	}
}
func TestAbortAndConcurrentRead(t *testing.T) {
	k := Scope{Repo: "sample", Policy: "p"}
	c := new(Cache)
	docs := []Document{{"hello.go", "package p\nfunc F(x int) int { return x }"}}
	ctx := context.Background()
	deny := errors.New("denied")
	if _, e := c.Refresh(ctx, k, "a", docs, func() error { return deny }); !errors.Is(e, deny) {
		t.Fatal(e)
	}
	if _, e := c.Refresh(ctx, k, "a", append(docs, docs...), func() error { return nil }); e == nil {
		t.Fatal("duplicate")
	}
	if _, e := c.Refresh(ctx, k, "a", []Document{{"../a.go", ""}}, func() error { return nil }); e == nil {
		t.Fatal("escape")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := c.Refresh(ctx, k, "a", docs, func() error { return nil }); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
}

func TestManifestSurvivesEvictionNotRevocation(t *testing.T) {
	c := new(Cache)
	key := Scope{Repo: "repo", Policy: "v"}
	ok := func() error { return nil }
	refresh := func(commit string, docs []Document) Stats {
		t.Helper()
		out, err := c.Refresh(context.Background(), key, commit, docs, ok)
		if err != nil {
			t.Fatal(err)
		}
		return out.Stats
	}
	many := []Document{{"one.py", string(make([]byte, maxWeight))}, {"two.py", ""}}
	if s := refresh("a", many); s.Comparable {
		t.Fatal(s)
	}
	if _, err := c.Refresh(context.Background(), key, "failed", nil, func() error { return errors.New("denied") }); err == nil {
		t.Fatal("denial ignored")
	}
	if s := refresh("b", many[1:]); !s.Comparable || s.Previous != "a" || s.Removed != 1 || s.Reused != 0 {
		t.Fatal(s)
	}
	c.Clear()
	if s := refresh("c", nil); s.Comparable || s.Previous != "" {
		t.Fatal(s)
	}
	for j := 0; j < maxScopes+1; j++ {
		key.Repo = string(rune('a' + j))
		refresh("x", many[1:])
	}
	key.Repo = "a"
	if s := refresh("d", nil); s.Comparable {
		t.Fatal(s)
	}
}
