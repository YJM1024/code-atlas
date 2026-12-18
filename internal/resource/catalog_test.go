package resource

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCatalogRevisionAndScope(t *testing.T) {
	ctx := context.Background()
	query := Lookup{Protocol: "grpc", Service: "PaymentGrpc", Method: "authorize"}
	services := []Service{
		{ID: "payment", Repo: "gh/payment", Endpoints: []Lookup{query}, Environment: "dev", Version: "2"},
		{ID: "orders", Repo: "gh/orders", Calls: []Lookup{query}},
	}
	data, err := json.Marshal(services)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "services.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a, err := OpenCatalog(path, public)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := OpenCatalog(path, public)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := a.TestConnection(ctx)
	if err != nil || pin == b.digest {
		t.Fatal("unlocked catalog")
	}
	if _, err := b.ResolveEndpoint(ctx, query); !errors.Is(err, ErrNoMatch) {
		t.Fatal(err)
	}
	page, err := a.ListServices(ctx, "payment", 0)
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	page.Items[0].Endpoints[0].Method = "mutated"
	svc, err := a.GetService(ctx, "payment")
	if err != nil || svc.Endpoints[0] != query {
		t.Fatal(svc, err)
	}
	svc.Endpoints[0].Method = "mutated"
	eps, err := a.ListEndpoints(ctx, "payment", 0)
	if err != nil || len(eps.Items) != 1 || eps.Items[0] != query {
		t.Fatal(eps, err)
	}
	providers, err := a.ResolveEndpoint(ctx, Lookup{Service: "PaymentGrpc"})
	if err != nil || len(providers) != 1 || providers[0].Origin != pin || len(providers[0].Missing) == 0 || providers[0].Environment != "dev" {
		t.Fatal(providers, err)
	}
	callers, err := a.FindCallers(ctx, query)
	if err != nil || len(callers) != 1 || callers[0].RepositoryID != "gh/orders" {
		t.Fatal(callers, err)
	}
	deps, err := a.FindDependencies(ctx, "orders")
	if err != nil || len(deps) != 1 || deps[0].Match != query {
		t.Fatal(deps, err)
	}
	ids, err := Candidates(data, public, query, true)
	if err != nil || len(ids) != 1 || ids[0] != "gh/orders" {
		t.Fatal(ids, err)
	}
	limited := WithPermission(ctx, func(id string) bool { return id == "gh/payment" })
	if got, err := a.FindCallers(limited, query); !errors.Is(err, ErrDenied) || len(got) > 0 {
		t.Fatal(got, err)
	}
	if got, err := Candidates(data, public[1:], query, true); !errors.Is(err, ErrDenied) || len(got) > 0 {
		t.Fatal(got, err)
	}
	if _, err := a.ResolveEndpoint(ctx, Lookup{Protocol: "unknown"}); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := ParseCatalog(nil, public); !errors.Is(err, ErrNotConfigured) {
		t.Fatal(err)
	}
	if _, err := OpenCatalog(path+".missing", public); !errors.Is(err, ErrCatalog) {
		t.Fatal(err)
	}
	if _, err := ParseCatalog([]byte("null"), public); !errors.Is(err, ErrCatalog) {
		t.Fatal(err)
	}
}

func TestCatalogAmbiguityAndPagination(t *testing.T) {
	var services []Service
	for i := 0; i < 65; i++ {
		services = append(services, Service{ID: "service", Repo: public[i%2].ID, Endpoints: []Lookup{{Protocol: "message", Topic: "order"}}})
	}
	data, err := json.Marshal(services)
	if err != nil {
		t.Fatal(err)
	}
	a, err := ParseCatalog(data, public)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := a.GetService(ctx, "service"); err == nil {
		t.Fatal("ambiguous service silently chosen")
	}
	all, err := a.ResolveService(ctx, "service")
	if err != nil || len(all) != 65 {
		t.Fatal(len(all), err)
	}
	first, err := a.ListServices(ctx, "", 0)
	if err != nil || first.Next != 64 || len(first.Items) != 64 {
		t.Fatal(first, err)
	}
	next, err := a.ListServices(ctx, "", first.Next)
	if err != nil || next.Next != 0 || len(next.Items) != 1 {
		t.Fatal(next, err)
	}
	ids, err := Candidates(data, public, Lookup{Topic: "order"}, false)
	if err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
}
