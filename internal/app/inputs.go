package app

import (
	"bytes"
	"codeatlas/internal/resource"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// A trusted local operator may supply public, non-secret assumptions. Paths
// come only from the process environment and a validated environment ID.
type InputFile struct {
	Inputs   map[string]string  `json:"inputs,omitempty"`
	Services []resource.Service `json:"services,omitempty"`
}

func pinInputs(env *Environment) error {
	if env.InputDigest != "" {
		return nil
	}
	if !simpleID.MatchString(env.ID) {
		return invalid("环境标识无效")
	}
	if root := os.Getenv("ATLAS_INPUTS"); root != "" {
		name := filepath.Join(root, env.ID+".json")
		f, err := os.Open(name)
		if err != nil {
			return invalid("缺少已配置的环境输入文件 " + env.ID)
		}
		defer f.Close()
		data, err := LimitRead(f, 512<<10)
		if err != nil {
			return invalid("环境输入文件超出限制")
		}
		var input InputFile
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF {
			return invalid("环境输入格式无效")
		}
		if err := validateInputs(input.Inputs); err != nil {
			return err
		}
		if env.Catalog {
			if input.Services == nil {
				return invalid("当前环境需要服务目录")
			}
			b, _ := json.Marshal(input.Services)
			if _, err := resource.ParseCatalog(b, env.Repos); err != nil {
				return err
			}
			env.Services = input.Services
		}
		env.Inputs = input.Inputs
	} else if env.Catalog {
		return invalid("请配置 ATLAS_INPUTS 目录中的环境文件，或停用目录辅助检索")
	}
	env.InputDigest = hash([]any{env.Catalog, env.Services, env.Inputs})
	return nil
}

func inputsChanged(env Environment) bool {
	prev := env.InputDigest
	env.InputDigest = ""
	env.Services = nil
	env.Inputs = nil
	return pinInputs(&env) != nil || env.InputDigest != prev
}
