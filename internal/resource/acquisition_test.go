package resource

import (
	"context"
	"errors"
	"testing"
)

func TestAccessStartsBeforeResolve(t *testing.T) {
	f, r := newFixture(t)
	locked := f.revision("a", "hello", "100644")
	for _, tt := range []struct {
		deny, abort bool
		state       string
	}{{false, false, "verified"}, {true, false, "denied"}, {false, true, "failed"}} {
		var observations []Access
		ctx := WithAccess(context.Background(), func(a Access) { observations = append(observations, a) })
		ctx = WithPermission(ctx, func(string) bool { return !tt.deny })
		if tt.abort {
			ctx = WithResolved(ctx, func(Repo) error { return errors.New("stop") })
		}
		repos, err := Acquire(ctx, t.TempDir(), []Repo{r})
		Release(repos)
		if (err == nil) != (tt.state == "verified") || len(observations) < 2 || observations[0].State != "requested" {
			t.Fatal(observations, err)
		}
		last := observations[len(observations)-1]
		if last.State != tt.state || last.Repo != r.ID {
			t.Fatal(observations)
		}
		if tt.state == "verified" && (last.Locked != locked || last.Actual != locked) {
			t.Fatal(last)
		}
		if tt.deny && (last.Locked != "" || last.Actual != "") {
			t.Fatal(last)
		}
	}
}
