package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"codeatlas/internal/analysis"
	"codeatlas/internal/intel"
	"codeatlas/internal/resource"
)

// runIndex processes a stream of pinned, local manifests from the trusted
// operator. Every line reopens the mirror. No service token, SDK or API client.
func runIndex(ctx context.Context, in io.Reader, out io.Writer) error {
	if os.Getenv("ATLAS_MIRRORS") == "" {
		return errors.New("index 只支持本地 ATLAS_MIRRORS")
	}
	dir, err := os.MkdirTemp("", "atlas-index-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cache := new(intel.Cache)
	scanner := bufio.NewScanner(in)
	for scanner.Scan() {
		var msg struct {
			Repo  resource.Repo `json:"repo"`
			Allow []string      `json:"allow"`
			Deny  []string      `json:"deny"`
			Hints []string      `json:"hints"`
		}
		dec := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
		dec.DisallowUnknownFields()
		if dec.Decode(&msg) != nil || dec.Decode(new(any)) != io.EOF || len(msg.Repo.Commit) != 40 || len(msg.Allow) == 0 || len(msg.Hints) > 32 {
			return errors.New("需要固定提交、授权目录和有效的清单")
		}
		msg.Repo.Ref = msg.Repo.Commit
		repos, err := resource.Acquire(ctx, dir, []resource.Repo{msg.Repo})
		if err != nil {
			return err
		}
		result, err := analysis.PrepareIndex(ctx, cache, repos[0], msg.Allow, msg.Deny, msg.Hints)
		resource.Release(repos)
		if err != nil {
			return err
		}
		if err = json.NewEncoder(out).Encode(result); err != nil {
			return err
		}
	}
	return scanner.Err()
}
