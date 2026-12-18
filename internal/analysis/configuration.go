package analysis

import (
	"path"
	"regexp"
	"strings"
)

var propertyLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z_0-9.-]*)\s*[:=]\s*(.*)$`)

// Only keys actually observed at code read sites qualify. Do not export
// arbitrary configuration values, comments, interpolation or YAML aliases.
func (x *index) declarations() {
	if len(x.readKeys) == 0 {
		return
	}
	for _, f := range x.files {
		ext := path.Ext(f.name)
		if ext != ".properties" && ext != ".yaml" && ext != ".yml" {
			continue
		}
		type level struct {
			depth int
			key   string
		}
		var stack []level
		for i, line := range strings.Split(f.body, "\n") {
			stripped := strings.TrimLeft(line, " ")
			if stripped == "" || strings.HasPrefix(stripped, "#") {
				continue
			}
			depth := len(line) - len(stripped)
			for len(stack) > 0 && depth <= stack[len(stack)-1].depth {
				stack = stack[:len(stack)-1]
			}
			m := propertyLine.FindStringSubmatch(stripped)
			if m == nil {
				continue
			}
			key, val := m[1], strings.TrimSpace(m[2])
			if len(stack) > 0 {
				key = stack[len(stack)-1].key + "." + key
			}
			if len(key) > 96 {
				continue
			}
			if ext != ".properties" && val == "" {
				stack = append(stack, level{depth, key})
				continue
			}
			sites := x.readKeys[key]
			if len(sites) == 0 {
				continue
			}
			if len(x.declared) >= 512 {
				x.truncated = true
				return
			}
			detail := "配置文件声明 " + key
			if len(val) <= 16 && (decimal.MatchString(val) || val == "true" || val == "false") {
				detail += " = " + val
			}
			s := x.source(f.name, key, "配置 "+key)
			s.add(Step{File: f.name, Function: key, Line: i + 1, End: i + 1, Kind: "declaration", Detail: detail, Note: "未核实加载顺序、环境覆盖或实际生效值"})
			x.configs = append(x.configs, s)
			x.declared[s.ID] = key
		}
	}
}
