package main

import (
	"codeatlas/internal/analysis"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (rt roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }
func TestRanker(t *testing.T) {
	if _, err := ranker("https://host.invalid", "test"); err == nil {
		t.Fatal("模型越出回环地址")
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	response := `{"choices":[{"message":{"content":"[\"rule.go\"]"}}]}`
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		b, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(b), "rule.go") {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	m, err := ranker("http://localhost:8765/v1/chat/completions", "local-test")
	if err != nil {
		t.Fatal(err)
	}
	obs := analysis.Observation{Repository: "sample", Question: "rule", Files: []string{"rule.go"}}
	v, err := m.Select(context.Background(), obs)
	if err != nil || len(v) != 1 || v[0] != "rule.go" {
		t.Fatal(v, err)
	}
	response = "{}"
	if _, err := m.Select(context.Background(), obs); err == nil {
		t.Fatal("忽略无效模型响应")
	}
}

func TestBoundedModelTransport(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	m := localRanker{"http://127.0.0.1:18765/v1/chat/completions", "testing"}
	payload := `{"calls":[{"tool":"search","query":"x"}]}`
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": payload}}}, "usage": map[string]int{"total_tokens": 313}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})
	turn := analysis.TurnRequest{Instructions: "test", Round: 1}
	out, err := m.Turn(context.Background(), turn)
	if err != nil || out.Tokens == nil || *out.Tokens != 313 || out.Cost != nil || len(out.Calls) != 1 {
		t.Fatal("模型用量或观察错误")
	}
	for _, body := range []string{`{"calls":[],"tokens":99}`, `{"calls":[{}],"answer":{}}`, `{"answer":{}}{}`, `{"answer":{},"approval":true}`} {
		payload = body
		if _, err := m.Turn(context.Background(), turn); err == nil {
			t.Fatal("未拒绝格式无效或篡改指标的响应")
		}
	}
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := m.Turn(ctx, turn); err == nil || time.Since(start) > time.Second {
		t.Fatal("慢下游无法及时中止")
	}
}

func TestStatementAdapter(t *testing.T) {
	n := 21
	r, err := decodeTurn(`{"facts":[{"source":"e2","text":"条件成立时提前结束"},{"source":"e1","text":"其他分支继续处理"}],"unknowns":["部署状态未知"]}`, &n)
	if err != nil || r.Answer == nil || r.Answer.SummaryEvidence != "e2" || len(r.Answer.Rows) != 2 || r.Answer.Rows[1].Evidence["finding"][0] != "e1" || len(r.Answer.Unknowns) != 1 {
		t.Fatal(err)
	}
	for _, sample := range []string{`{"facts":[]}`, `{"facts":[{"source":"e1","text":""}]}`, `{"facts":[{"source":"e1","text":"abc"}],"calls":[{}]}`, `{"facts":[{"source":"e1","text":"abc","approval":true}]}`} {
		resp, err := decodeTurn(sample, &n)
		if err == nil || resp.Answer != nil || resp.Tokens == nil || *resp.Tokens != 21 {
			t.Fatal("错误格式未隔离或漏记用量")
		}
	}
}
