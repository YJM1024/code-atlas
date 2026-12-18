// raa runs the Go Responses loop, or serves its tools to the two external runtimes.
package main

import (
	"bufio"
	"bytes"
	"codeatlas/internal/raa"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type obj = map[string]any
type config struct {
	Request                      raa.Request `json:"request"`
	Mirror, Log, Revoked, Prompt string
	Schema, Tool                 obj
}

func rpc(w *raa.Workspace, c config, mode string) error {
	s := bufio.NewScanner(os.Stdin)
	s.Buffer(make([]byte, 4096), 1<<20)
	enc := json.NewEncoder(os.Stdout)
	for s.Scan() {
		var r struct {
			ID     any `json:"id"`
			Method string
			Params struct {
				Arguments             raa.Input
				Name, ProtocolVersion string
			}
		}
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			return err
		}
		if r.ID == nil {
			continue
		}
		response := obj{"jsonrpc": "2.0", "id": r.ID}
		switch r.Method {
		case "initialize":
			response["result"] = obj{"protocolVersion": r.Params.ProtocolVersion, "capabilities": obj{"tools": obj{}}, "serverInfo": obj{"name": "atlas", "version": "1.0.0"}}
		case "tools/list":
			response["result"] = obj{"tools": []obj{{"name": c.Tool["name"], "description": c.Tool["description"], "inputSchema": c.Tool["parameters"], "annotations": obj{"readOnlyHint": true, "openWorldHint": false}}}}
		case "tools/call":
			if r.Params.Name != c.Tool["name"] {
				return errors.New("unexpected tool")
			}
			text, err := w.Call(r.Params.Arguments)
			if err != nil {
				text = "STOP: scope, tool or resource limit"
			}
			response["result"] = obj{"content": []obj{{"type": "text", "text": text}}, "isError": err != nil}
			if err != nil {
				if err = enc.Encode(response); err != nil {
					return err
				}
				return errors.New("stopped")
			}
		case "ping":
			response["result"] = obj{}
		default:
			response["error"] = obj{"code": -32601, "message": "unsupported"}
		}
		if err := enc.Encode(response); err != nil {
			return err
		}
	}
	return s.Err()
}

type answer struct {
	Status string            `json:"status"`
	Output []json.RawMessage `json:"output"`
	Usage  json.RawMessage   `json:"usage"`
	Model  string            `json:"model"`
}

func generate(ctx context.Context, body obj) (answer, error) {
	var out answer
	raw, e := json.Marshal(body)
	if e != nil {
		return out, e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/responses", bytes.NewReader(raw))
	if e != nil {
		return out, e
	}
	key := os.Getenv("OPENAI_API_KEY")
	if key == "" {
		return out, errors.New("missing key")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return out, errors.New("transport")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return out, fmt.Errorf("http_%d", resp.StatusCode)
	}
	e = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out)
	return out, e
}
func run(ctx context.Context, c config, w *raa.Workspace) error {
	items := []any{obj{"role": "user", "content": c.Prompt}}
	for turn := 0; turn < 8; turn++ {
		if err := w.Check(); err != nil {
			return err
		}
		result, e := generate(ctx, obj{"model": c.Request.Model, "reasoning": obj{"effort": c.Request.Effort}, "input": items, "tools": []obj{c.Tool}, "max_output_tokens": 2400, "parallel_tool_calls": true, "store": false, "include": []string{"reasoning.encrypted_content"}, "text": obj{"format": obj{"type": "json_schema", "name": "findings", "strict": true, "schema": c.Schema}}})
		if e != nil {
			return e
		}
		if e = json.NewEncoder(os.Stdout).Encode(obj{"usage": result.Usage, "model": result.Model}); e != nil {
			return e
		}
		if result.Status != "completed" || !strings.HasPrefix(result.Model, c.Request.Model) {
			return errors.New("incomplete_or_model")
		}
		var outputs []any
		var final string
		for _, item := range result.Output {
			var v struct {
				Type, Name, Arguments string
				Call                  string `json:"call_id"`
				Content               []struct{ Type, Text string }
			}
			if json.Unmarshal(item, &v) != nil {
				return errors.New("invalid item")
			}
			switch v.Type {
			case "function_call":
				if v.Name != c.Tool["name"] {
					return errors.New("tool")
				}
				var x raa.Input
				if json.Unmarshal([]byte(v.Arguments), &x) != nil {
					return errors.New("arguments")
				}
				txt, err := w.Call(x)
				if err != nil {
					return err
				}
				outputs = append(outputs, obj{"type": "function_call_output", "call_id": v.Call, "output": txt})
			case "message":
				for _, p := range v.Content {
					if p.Type == "output_text" {
						final += p.Text
					}
				}
			case "reasoning":
			default:
				continue
			}
			items = append(items, item)
		}
		if len(outputs) > 0 {
			items = append(items, outputs...)
			continue
		}
		if final == "" {
			return errors.New("no answer")
		}
		if err := w.Check(); err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(obj{"final": final})
	}
	return errors.New("turn limit")
}
func execute() error {
	if len(os.Args) != 3 {
		return errors.New("usage: raa native|mcp config.json")
	}
	b, err := os.ReadFile(os.Args[2])
	if err != nil {
		return err
	}
	var c config
	if err = json.Unmarshal(b, &c); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(c.Request.Seconds)*time.Second)
	defer cancel()
	log, err := os.OpenFile(c.Log, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	w, err := raa.Open(ctx, c.Mirror, c.Request, log, c.Revoked)
	if err != nil {
		return err
	}
	switch os.Args[1] {
	case "native":
		return run(ctx, c, w)
	case "mcp":
		return rpc(w, c, "mcp")
	}
	return errors.New("mode")
}
func main() {
	if e := execute(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
