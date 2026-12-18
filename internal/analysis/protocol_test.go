package analysis

import (
	"codeatlas/internal/resource"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func fixture(id, fileName, code string) *index {
	x := newIndex(resource.Repo{ID: id, Commit: strings.Repeat("a", 40)})
	x.addFile(fileName, code)
	if err := x.protocols(context.Background()); err != nil {
		panic(err)
	}
	return x
}
func TestMessage(t *testing.T) {
	src := fixture("sample/publisher", "Invoice.java", `class Invoice { void notify() {
 // producer.send("other", fake);
 producer.send("settled", event);
 producer.send("settled", correction);
} }`)
	dst := fixture("sample/consumer", "Archive.java", `class Archive {
 @KafkaListener(topics = "settled", groupId = "audit")
 public void store(Event event) {
   if (event == null) {throw new Error();}
   storage.save(event);
 }
}`)
	skip := fixture("sample/unrelated", "Side.java", `class Side { @KafkaListener(topics = "cancelled") void ignored() {} }`)
	if len(src.bindings) != 2 || len(dst.bindings) != 1 || len(skip.bindings) != 1 || src.bindings[0].Lookup != dst.bindings[0].Lookup || src.bindings[0].Lookup == skip.bindings[0].Lookup || src.bindings[0].src.ID == src.bindings[1].src.ID {
		t.Fatal("invalid topic matches", src.bindings, dst.bindings)
	}
}
func TestAlternateLanguages(t *testing.T) {
	server := fixture("other/api", "main.py", `@app.post("/invoice")
def submit(invoice): pass`)
	client := fixture("other/app", "app.ts", `axios.post("https://service/invoice", invoice)`)
	if len(server.bindings) != 1 || len(client.bindings) != 1 || server.bindings[0].Lookup != client.bindings[0].Lookup || server.bindings[0].caller == client.bindings[0].caller {
		t.Fatal("cross-language route mismatch")
	}
}

type badModel struct{}

func (badModel) Name() string { return "outside" }
func (badModel) Select(_ context.Context, obs Observation) ([]string, error) {
	return []string{"../secret"}, nil
}
func TestPublicConstraints(t *testing.T) {
	req := sock(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		modify func(*Request)
	}{
		{"model escaped scope", func(r *Request) { r.Model = badModel{} }},
		{"unverified commit", func(r *Request) { r.Repos[0].Commit = strings.Repeat("0", 40) }},
		{"file budget", func(r *Request) { r.MaxFiles = 1 }},
	} {
		r := req
		r.Repos = slices.Clone(req.Repos)
		tc.modify(&r)
		if _, err := Analyze(ctx, r); err == nil {
			t.Fatal(tc.name)
		}
	}
	denied := resource.WithPermission(ctx, func(id string) bool { return id != "gh/payment" })
	if _, err := Analyze(denied, req); !errors.Is(err, resource.ErrDenied) {
		t.Fatal("permission denial not propagated", err)
	}
	req.MaxTasks = 1
	r, err := Analyze(ctx, req)
	if err != nil || len(r.Unknowns) == 0 || len(r.Tasks) != 1 {
		t.Fatal(err, r.Unknowns)
	}
	req.MaxTasks = 3
	req.Entry = "gh/payment"
	req.Repos = req.Repos[1:2]
	r, err = Analyze(ctx, req)
	if err != nil || len(r.Rows) == 0 || contains(r, "shipOrder") {
		t.Fatal("unfounded claim for missing upstream", err, r.Unknowns)
	}
}

func contains(r Result, term string) bool {
	raw, _ := json.Marshal(r)
	var v any
	_ = json.Unmarshal(raw, &v)
	return strings.Contains(fmt.Sprint(v), term)
}

func validate(t *testing.T, r Result) {
	t.Helper()
	ids := map[string]Source{}
	for _, s := range r.Sources {
		if s.ID == "" || strings.ContainsAny(s.ID, "/:") || ids[s.ID].ID != "" || len(s.Steps) == 0 {
			t.Fatal(s)
		}
		ids[s.ID] = s
		steps := map[string]bool{}
		for _, st := range s.Steps {
			if st.ID == "" || st.Detail == "" || st.File == "" || st.Line <= 0 || st.End < st.Line || steps[st.ID] || st.Parent != "" && !steps[st.Parent] {
				t.Fatal(st)
			}
			steps[st.ID] = true
		}
	}
	evidence := map[string]bool{}
	for _, e := range r.Evidence {
		if e.ID == "" || evidence[e.ID] || len(e.Sources) == 0 {
			t.Fatal(e)
		}
		evidence[e.ID] = true
		valid := map[string]bool{}
		for _, id := range e.Sources {
			if ids[id].ID == "" {
				t.Fatal("missing source", id)
			}
			for _, st := range ids[id].Steps {
				valid[id+"/"+st.ID] = true
			}
		}
		for _, l := range e.Links {
			if !valid[l.From] || !valid[l.To] || l.Detail == "" {
				t.Fatal("bad link", l)
			}
		}
	}
	if !evidence[r.SummaryEvidence] || len(r.Rows) == 0 || r.Summary == "" {
		t.Fatal(r.Summary, r.Unknowns)
	}
	for _, row := range r.Rows {
		for _, col := range r.Columns {
			refs := append(slices.Clone(row.Evidence["*"]), row.Evidence[col.ID]...)
			if row.Cells[col.ID] == "" || len(refs) == 0 {
				t.Fatal("blank cell", row)
			}
			for _, id := range refs {
				if !evidence[id] {
					t.Fatal("dangling evidence", id)
				}
			}
		}
	}
}

func checkout(t *testing.T, id, name, body string) resource.Repo {
	t.Helper()
	dir := t.TempDir()
	url := "https://github.com/example/" + id
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"remote", "add", "origin", url}, {"add", name}, {"-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "--quiet", "-m", "fixture"}} {
		if raw, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(raw))
		}
	}
	return repo(t, dir, id, url)
}
func TestRoutes(t *testing.T) {
	body, err := os.ReadFile("testdata/routes.py")
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Repos: []resource.Repo{checkout(t, "demo", "routes.py", string(body))}, Question: "inspect_sample 的分支、异常和返回是什么？", Hints: []string{"inspect_sample"}}
	r, err := Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	validate(t, r)
	if len(r.Unknowns) > 0 || !contains(r, "HTTP GET /samples/{}") || !contains(r, "抛出 HTTPException") || !contains(r, "正常返回值") {
		t.Fatal(r.Sources, r.Unknowns)
	}
	t.Log(r.Summary)
}
