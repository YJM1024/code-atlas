package main

import (
	"codeatlas/internal/raa"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestProviderErrorsAndRedirects(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	t.Setenv("OPENAI_API_KEY", "")
	if _, err := generate(context.Background(), obj{}); err == nil {
		t.Fatal("empty key")
	}
	t.Setenv("OPENAI_API_KEY", "placeholder")
	for _, code := range []int{0, 307, 429, 500, 200} {
		calls := 0
		http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.URL.String() != "https://api.openai.com/v1/responses" || req.Method != "POST" {
				t.Fatal(req.URL)
			}
			if code == 0 {
				return nil, errors.New("private detail")
			}
			text := "private detail"
			if code == 200 {
				text = `{"model":"fixture","status":"completed","output":[],"usage":{"input_tokens":50}}`
			}
			return &http.Response{StatusCode: code, Header: http.Header{"Location": []string{"https://example.org/no"}}, Body: io.NopCloser(strings.NewReader(text))}, nil
		})
		out, err := generate(context.Background(), obj{})
		if code == 200 {
			if err != nil || out.Model != "fixture" || !json.Valid(out.Usage) {
				t.Fatal("missing output")
			}
		} else if err == nil || strings.Contains(err.Error(), "private detail") {
			t.Fatal("failure not isolated")
		}
		if calls != 1 {
			t.Fatal("followed redirect or retried")
		}
	}
}

func TestRPCProtocol(t *testing.T) {
	oldin, oldout := os.Stdin, os.Stdout
	t.Cleanup(func() { os.Stdin = oldin; os.Stdout = oldout })
	r, in, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	out, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer out.Close()
	os.Stdin = r
	os.Stdout = w
	io.WriteString(in, `{"id":1,"method":"initialize","params":{"protocolVersion":"v"}}
{"method":"notifications/initialized"}
{"id":2,"method":"tools/list"}
{"id":3,"method":"resources/list"}
{"id":4,"method":"tools/call","params":{"name":"other"}}
`)
	in.Close()
	if err := rpc(&raa.Workspace{}, config{Tool: obj{"name": "inspect_repository"}}, "mcp"); err == nil {
		t.Fatal("unregistered tool")
	}
	w.Close()
	b, err := io.ReadAll(out)
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(rows) != 3 || !strings.Contains(rows[0], `"protocolVersion":"v"`) || !strings.Contains(rows[1], `"readOnlyHint":true`) || !strings.Contains(rows[1], "inspect_repository") || !strings.Contains(rows[2], "-32601") {
		t.Fatal(rows)
	}
}
