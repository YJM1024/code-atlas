package analysis

import (
	"codeatlas/internal/resource"
	"context"
	"sort"

	"path"
	"regexp"
	"slices"
	"strings"
)

// Each binding has a separate source. Only normalized protocol keys are used to
// find candidates. The claim is deliberately limited to the observed binding.
type binding struct {
	endpoint
	src Source
}

func (e endpoint) label() string {
	switch e.Protocol {
	case "http":
		return "HTTP " + e.Method + " " + e.Path
	case "message":
		return "消息主题 " + e.Topic
	default:
		return e.Protocol + " " + e.Service + "." + e.Method
	}
}
func location(f file, start, end int, fn, kind, detail string) Step {
	return Step{File: f.name, Function: fn, Line: f.line(start), End: f.line(end), Kind: kind, Detail: detail, Note: "按静态声明核对，运行版本和实际调用结果需另证"}
}
func (x *index) bind(e endpoint, steps ...Step) {
	if len(steps) == 0 {
		return
	}
	direction := "提供"
	if e.caller {
		direction = "调用"
		if steps[0].Kind == "binding" {
			direction = "客户端声明"
		}
	}
	if e.Protocol == "graphql" && !e.caller {
		direction = "Schema 声明"
	}
	if e.Protocol == "message" {
		direction = "订阅"
		if e.caller {
			direction = "发送"
		}
	}
	if len(x.bindings) >= 2048 {
		x.truncated = true
		return
	}
	s := x.source(steps[0].File, steps[0].Function, direction+" "+e.label())
	for _, st := range steps {
		s.add(st)
	}
	x.bindings = append(x.bindings, binding{e, s})
}

var placeholders = pattern(`\{[^}]+\}|:\w+|<[^>]+>`)

func route(s string) string { return placeholders.ReplaceAllString(path.Clean("/"+s), "{}") }
func httpKey(method, p string, client bool) endpoint {
	return endpoint{resource.Lookup{Protocol: "http", Method: strings.ToUpper(method), Path: route(p)}, client}
}
func between(s string, p []int, k int) string {
	if len(p) <= 2*k+1 || p[2*k] < 0 {
		return ""
	}
	return s[p[2*k]:p[2*k+1]]
}
func (x *index) httpJava(f file) {
	x.jaxMethods(f)
	root := pattern(`@Path\("([/\w{}.-]+)"\)[^{}]*?\bclass\s+(\w+)\s+implements\s+(\w+)`).FindStringSubmatchIndex(f.body)
	if root == nil || x.quoted(f, root[0]) {
		return
	}
	base := between(f.body, root, 1)
	api := x.named(between(f.body, root, 3) + ".java")
	prefix := location(f, root[0], root[1], between(f.body, root, 2), "entry", "资源类提供 HTTP 路由前缀 "+base)
	x.routes(f, api, base, []Step{prefix}, 0)
}
func (x *index) routes(impl, api file, base string, prefix []Step, level int) {
	if level > 2 {
		return
	}
	for _, p := range pattern(`(?:@(GET|POST|DELETE|PATCH|PUT)\b\s*)?@Path\("([/\w{}.-]+)"\)[^;]*?\b([\w<>]+)\s+(\w+)\s*\([^;]*;|@(GET|POST|DELETE|PATCH|PUT)\b[^;]*?\b([\w<>]+)\s+(\w+)\s*\([^;]*;`).FindAllStringSubmatchIndex(api.body, -1) {
		verb, sub, result, fn := between(api.body, p, 1), between(api.body, p, 2), between(api.body, p, 3), between(api.body, p, 4)
		if fn == "" {
			verb, result, fn = between(api.body, p, 5), between(api.body, p, 6), between(api.body, p, 7)
		}
		if fn == "" || x.quoted(api, p[0]) {
			continue
		}
		subPath := route(base + "/" + sub)
		method := pattern(`\bpublic\s+[\w<>]+\s+` + regexp.QuoteMeta(fn) + `\s*\([^)]*\)\s*\{`).FindStringIndex(impl.body)
		if method == nil || x.quoted(impl, method[0]) {
			continue
		}
		stages := append(slices.Clone(prefix), location(api, p[0], p[1], fn, "binding", "接口声明 "+verb+" "+subPath))
		stages = append(stages, location(impl, method[0], method[1], fn, "call", "资源实现 "+fn))
		chunk := braced(impl.body[method[1]:])
		if verb == "" {
			typ := capture(file{body: chunk}, `return new (\w+)\(`)
			if typ != "" {
				x.routes(x.named(typ+".java"), x.named(result+".java"), subPath, stages, level+1)
			}
			continue
		}

		x.bind(httpKey(verb, subPath, false), stages...)
	}
}
func braced(source string) string {
	depth := 1
	for i, c := range source {
		switch c {
		case '{':
			depth++
		case '}':
			depth--
		}
		if depth == 0 {
			return source[:i]
		}
	}
	return ""
}

var messageRules = []struct {
	pattern *regexp.Regexp
	caller  bool
}{
	{pattern(`(?:consumer|bus|broker|channel)\.subscribe\(\s*["']([\w.-]+)["']\s*,\s*(\w+)`), false},
	{pattern(`@KafkaListener\s*\(\s*topics\s*=\s*"([\w.-]+)"[^)]*\)\s*(?:public\s+)?\w+\s+(\w+)\s*\([^)]*\)\s*\{`), false},
	{pattern(`\b(?:kafka\w*|producer|bus|publisher|channel|broker)\.(send|publish)\s*\(\s*"([\w.-]+)"\s*,`), true},
}

func (x *index) messages(f file) {
	for _, rule := range messageRules {
		for _, p := range rule.pattern.FindAllStringSubmatchIndex(f.body, -1) {
			if x.quoted(f, p[0]) {
				continue
			}
			topic, fn := between(f.body, p, 1), between(f.body, p, 2)
			kind, detail := "entry", "订阅固定主题"
			if rule.caller {
				topic, fn = fn, topic
				kind, detail = "external_call", "提交发布请求，消息到达与消费待运行核对"
			}
			steps := []Step{location(f, p[0], p[1], fn, kind, detail+" "+topic)}

			x.bind(endpoint{resource.Lookup{Protocol: "message", Topic: topic}, rule.caller}, steps...)
		}
	}
}
func (x *index) protocols(ctx context.Context) error {
	x.declarations()
	for _, f := range x.files {
		if err := resource.CheckPermission(ctx, x.repo.ID); err != nil {
			return err
		}
		if len(x.bindings) >= 2048 {
			x.truncated = true
			break
		}
		switch path.Ext(f.name) {
		case ".java":
			x.httpJava(f)
			x.rpcJava(f)
			x.spring(f)
			x.messages(f)
		case ".properties", ".yaml", ".yml":
			continue
		case ".thrift":
			x.thrift(f)
		case ".graphql", ".gql":
			x.graphql(f)
		case ".proto":
			x.protobuf(f)
		default:
			if path.Ext(f.name) == ".go" {
				x.groups(f)
			}
			x.simpleHTTP(f)
			x.messages(f)
		}
	}
	return nil
}

var httpRules = []struct {
	expr   *regexp.Regexp
	client bool
}{
	{pattern(`(?mi)^[ \t]*(get|post|put|patch|delete)\s+["']([/{}\w.:-]+)["']\s+do\b`), false},
	{pattern(`@(?:app|router|api)\.(get|post|put|delete|patch)\(\s*["']([/{}\w.:-]+)["'][^)]*\)\s*(?:async\s+)?def\s+(\w+)\(`), false},
	{pattern(`(?:app|router|server)\.(get|post|put|delete|patch)\(\s*["']([/{}\w.:-]+)["'],\s*(\w+)`), false},
	{pattern(`(?:requests|axios|http|httpx|Net::HTTP|curl)\.(get|post|put|delete|patch|Get|Post)\(["'](?:https?://[\w.:-]+)?([/{}\w.-]+)["']`), true},
	{pattern(`(?:http|mux)\.HandleFunc\("(GET|POST|PUT|DELETE|PATCH)\s+([/{}\w.-]+)",\s*(\w+)`), false},
}

func (x *index) simpleHTTP(f file) {
	for _, rule := range httpRules {
		for _, m := range rule.expr.FindAllStringSubmatchIndex(f.body, -1) {
			if x.quoted(f, m[0]) {
				continue
			}
			method, p := between(f.body, m, 1), between(f.body, m, 2)
			fn, kind, detail := between(f.body, m, 3), "entry", "路由绑定处理方法"
			if fn == "" {
				fn = method
			}
			if rule.client {
				fn, kind, detail = method, "external_call", "调用固定 HTTP 路径"
			}
			x.bind(httpKey(method, p, rule.client), location(f, m[0], m[1], fn, kind, detail+" "+fn))
		}
	}
}
func (x *index) thrift(f file) {
	// Require both an IDL method and a Java client or server binding. A same-name
	// function alone gives no evidence of RPC dispatch.
	for _, decl := range pattern(`\bservice\s+(\w+)(?:\s+extends\s+[\w.]+)?\s*\{`).FindAllStringSubmatchIndex(f.body, -1) {
		service := between(f.body, decl, 1)
		scope := braced(f.body[decl[1]:])
		for _, m := range pattern(`(?m)^\s*(oneway\s+)?[\w<>.]+\s+(\w+)\s*\([^)]*\)(?:\s+throws\s*\([^)]*\))?`).FindAllStringSubmatchIndex(scope, -1) {
			fn := between(scope, m, 2)
			key := resource.Lookup{Protocol: "thrift", Service: service, Method: fn}
			detail := "Thrift 双向方法 " + service + "." + fn
			if between(scope, m, 1) != "" {
				detail = "Thrift 单向方法 " + service + "." + fn + "，无业务响应"
			}
			start := decl[1] + m[0]
			for start < len(f.body) && strings.ContainsRune(" \n\t\r", rune(f.body[start])) {
				start++
			}
			idl := location(f, start, decl[1]+m[1], fn, "binding", detail)
			for _, j := range x.files {
				if !strings.HasSuffix(j.name, ".java") || !strings.Contains(j.body, service+".") {
					continue
				}
				if strings.Contains(j.body, "implements "+service+".Iface") {
					handler := pattern(`\bpublic\s+[\w.<>]+\s+` + fn + `\s*\([^)]*\)(?:\s+throws\s+[\w., ]+)?\s*\{`).FindStringIndex(j.body)
					if handler == nil || x.quoted(j, handler[0]) {
						continue
					}
					steps := []Step{location(j, handler[0], handler[1], fn, "entry", "服务实现 "+service+".Iface."+fn), idl}
					typ := capture(j, `class\s+(\w+)\s+implements\s+`+service+`\.Iface`)
					for _, server := range x.files {
						if !strings.Contains(server.body, "new "+typ+"(") {
							continue
						}
						processor := pattern(`(\w+)\s*=\s*new\s+` + typ + `\(\);\s*\w+\s*=\s*new\s+` + service + `\.Processor\((\w+)\)`).FindStringSubmatchIndex(server.body)
						if processor != nil && !x.quoted(server, processor[0]) && between(server.body, processor, 1) == between(server.body, processor, 2) {
							steps = append(steps, location(server, processor[0], processor[1], service+".Processor", "binding", "处理器注入 "+typ))
						}
					}
					x.bind(endpoint{key, false}, steps...)
				}
				client := capture(j, `\b`+service+`\.Client\s+(\w+)\b`)
				if client != "" {
					for _, c := range pattern(`\b`+client+`\.`+fn+`\([^;]*\);`).FindAllStringIndex(j.body, -1) {
						if x.quoted(j, c[0]) {
							continue
						}
						x.bind(endpoint{key, true}, location(j, c[0], c[1], client+"."+fn, "external_call", "调用生成客户端的 "+fn), idl)
					}
				}
			}
		}
	}
}

type endpoint struct {
	resource.Lookup
	caller bool
}

func (x *index) quoted(f file, pos int) bool {
	bounds := x.literals[f.name]
	i := sort.Search(len(bounds), func(i int) bool { return bounds[i][0] > pos }) - 1
	return i >= 0 && pos < bounds[i][1]
}

// Keep explicit Java service and operation names. An interface declares a
// client contract, never by itself a runtime invocation.
func (x *index) rpcJava(f file) {
	if !strings.Contains(f.body, "@Grpc") {
		return
	}
	gr := pattern(`@Grpc\b(?:\s*\(\s*name\s*=\s*"([\w.]+)"[^)]*\))?[^;{}]*?\b(class|interface)\s+(\w+)`).FindStringSubmatchIndex(f.body)
	if gr == nil || x.quoted(f, gr[0]) {
		return
	}
	service := between(f.body, gr, 1)
	if service == "" {
		service = between(f.body, gr, 3)
	}
	client := between(f.body, gr, 2) == "interface"
	for _, m := range pattern(`@Unary\b(?:\([^)]*\))?\s*(?:@\w+\s*)?(?:public\s+)?[\w.<>]+\s+(\w+)\s*\(`).FindAllStringSubmatchIndex(f.body, -1) {
		if x.quoted(f, m[0]) {
			continue
		}
		fn := between(f.body, m, 1)
		x.bind(endpoint{resource.Lookup{Protocol: "grpc", Service: service, Method: fn}, client},
			location(f, m[0], m[1], fn, "binding", "声明一元方法 "+fn),
			location(f, gr[0], gr[1], between(f.body, gr, 3), "binding", "gRPC 服务标识 "+service))
	}
}

func (x *index) spring(f file) {
	if !strings.Contains(f.body, "Mapping") {
		return
	}
	base := capture(f, `@RequestMapping\s*\(\s*(?:(?:path|value)\s*=\s*)?"([/\w.-]+)"[^)]*\)[^;{}]*?\bclass\b`)
	for _, m := range pattern(`@(Get|Post|Patch|Put|Delete)Mapping\b(?:\s*\(\s*(?:(?:path|value)\s*=\s*)?"([/\w.{}-]+)"[^)]*\))?\s*(?:public\s+)?[\w.<>]+\s+(\w+)\s*\(`).FindAllStringSubmatchIndex(f.body, -1) {
		if x.quoted(f, m[0]) {
			continue
		}
		fn := between(f.body, m, 3)
		x.bind(httpKey(between(f.body, m, 1), base+"/"+between(f.body, m, 2), false), location(f, m[0], m[1], fn, "binding", "声明 HTTP 处理方法 "+fn))
	}
}

// SDL fields and operation selections are schema-level clues; neither proves
// that a particular resolver is mounted.
func (x *index) graphql(f file) {
	for _, m := range pattern(`(?i)\b(type\s+)?(query|mutation|subscription)\b[^{;]*\{`).FindAllStringSubmatchIndex(f.body, -1) {
		if x.quoted(f, m[0]) {
			continue
		}
		client := between(f.body, m, 1) == ""
		scope := braced(f.body[m[1]:])
		re := pattern(`(?m)^[ \t]*(\w+)\s*(?:\([^()]*\))?\s*:`)
		detail := "Schema 根字段 "
		if client {
			re = pattern(`^\s*(?:\w+\s*:\s*)?(\w+)`)
			detail = "操作首个根字段 "
		}
		for _, field := range re.FindAllStringSubmatchIndex(scope, -1) {
			fn := between(scope, field, 1)
			x.bind(endpoint{resource.Lookup{Protocol: "graphql", Service: strings.ToLower(between(f.body, m, 2)), Method: fn}, client}, location(f, m[1]+field[2], m[1]+field[3], fn, "binding", detail+fn))
		}
	}
}
func (x *index) protobuf(f file) {
	for _, m := range pattern(`\bservice\s+(\w+)\s*\{`).FindAllStringSubmatchIndex(f.body, -1) {
		if x.quoted(f, m[0]) {
			continue
		}
		service := between(f.body, m, 1)
		scope := braced(f.body[m[1]:])
		for _, p := range pattern(`\brpc\s+(\w+)\s*\(\s*([\w. ]+)\)\s*returns\s*\(\s*([\w. ]+)\)`).FindAllStringSubmatchIndex(scope, -1) {
			fn := between(scope, p, 1)
			detail := "gRPC 契约 " + service + "." + fn + "，输入 " + between(scope, p, 2) + "，输出 " + between(scope, p, 3)
			decl := location(f, m[1]+p[0], m[1]+p[1], fn, "contract", detail)
			s := x.source(f.name, fn, detail)
			s.add(decl)
			x.configs = append(x.configs, s)
			// A protocol alone does not choose the server. Look for a generated
			// client constructor or server base and a matching method position.
			for _, j := range x.files {
				if !strings.Contains(j.body, service) || !strings.Contains(j.body, fn) {
					continue
				}
				binding := pattern(`\b(\w+)\s*(?::?=)\s*(?:\w+\.)?(?:New` + service + `Client|` + service + `Stub)\s*\(`).FindStringSubmatch(j.body)
				if binding != nil {
					for _, site := range pattern(`\b`+binding[1]+`\.`+fn+`\s*\(`).FindAllStringIndex(j.body, -1) {
						if x.quoted(j, site[0]) {
							continue
						}
						x.bind(endpoint{resource.Lookup{Protocol: "grpc", Service: service, Method: fn}, true}, location(j, site[0], site[1], fn, "external_call", "生成客户端调用 "+fn), decl)
					}
				}
				if strings.Contains(j.body, "Unimplemented"+service+"Server") || strings.Contains(j.body, service+"Servicer") || strings.Contains(j.body, service+"ImplBase") {
					for _, handler := range x.funcs {
						if handler.filename == j.name && handler.name == fn {
							x.bind(endpoint{resource.Lookup{Protocol: "grpc", Service: service, Method: fn}, false}, handler.src.Steps[0], decl)
						}
					}
				}
			}
		}
	}
}

// jaxMethods handles annotations on concrete methods and client interfaces.
// Inherited server routes are separately resolved by routes().
func (x *index) jaxMethods(f file) {
	if !strings.Contains(f.body, "@Path(") {
		return
	}
	client := strings.Contains(f.body, "@RegisterRestClient")
	head := pattern(`\b(class|interface)\s+(\w+)[^;{]*\{`).FindStringSubmatchIndex(f.body)
	if head == nil || x.quoted(f, head[0]) || (!client && between(f.body, head, 1) == "interface") {
		return
	}
	base := capture(file{body: f.body[:head[0]]}, `@Path\s*\(\s*"([/\w.{}-]+)"\s*\)`)
	for _, m := range pattern(`(?:^|[;}\{])\s*((?:@[\w.]+(?:\s*\([^()]*\))?\s*)+)(?:public\s+)?(?:final\s+)?[\w.<>?, \t]+\s+(\w+)\s*\(`).FindAllStringSubmatchIndex(f.body[head[1]-1:], -1) {
		offset := head[1] - 1
		if x.quoted(f, offset+m[2]) {
			continue
		}
		annotations := file{body: between(f.body[offset:], m, 1)}
		method := capture(annotations, `@(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD)\b`)
		if method == "" {
			continue
		}
		sub := capture(annotations, `@Path\s*\(\s*"([/\w.{}-]+)"\s*\)`)
		if strings.Contains(annotations.body, "@Path(") && sub == "" {
			continue
		}
		fn := between(f.body[offset:], m, 2)
		ep := httpKey(method, base+"/"+sub, client)
		x.bind(ep, location(f, offset+m[2], offset+m[1], fn, "binding", "声明 "+ep.label()+" 的方法 "+fn))
	}
}

var groupPrefix = pattern(`\b(\w+)\s*:?=\s*(\w+)\.Group\(\s*"([/\w.:-]+)"`)
var groupMethod = pattern(`\b(\w+)\.(GET|POST|PUT|DELETE|PATCH|HEAD)\(\s*"([/\w.:-]+)"\s*,\s*([^\n;]*?)\)`)

func (x *index) groups(f file) {
	type prefix struct {
		root  string
		steps []Step
	}
	prefixes := map[string]prefix{}
	for _, m := range groupPrefix.FindAllStringSubmatchIndex(f.body, -1) {
		if x.quoted(f, m[0]) {
			continue
		}
		id, parent, sub := between(f.body, m, 1), between(f.body, m, 2), between(f.body, m, 3)
		p := prefixes[parent]
		root := route(p.root + "/" + sub)
		if len(p.steps) > 8 {
			continue
		}
		steps := append(slices.Clone(p.steps), location(f, m[0], m[1], id, "binding", "路由组 "+root))
		prefixes[id] = prefix{root, steps}
	}
	for _, m := range groupMethod.FindAllStringSubmatchIndex(f.body, -1) {
		if x.quoted(f, m[0]) {
			continue
		}
		p := prefixes[between(f.body, m, 1)]
		targets := strings.Split(between(f.body, m, 4), ",")
		handler := strings.TrimSpace(targets[len(targets)-1])
		if i := strings.LastIndexByte(handler, '.'); i >= 0 {
			handler = handler[i+1:]
		}
		if !safeKey.MatchString(handler) {
			continue
		}
		ep := httpKey(between(f.body, m, 2), p.root+"/"+between(f.body, m, 3), false)
		st := location(f, m[0], m[1], handler, "binding", "路由处理 "+handler)
		x.bind(ep, append([]Step{st}, p.steps...)...)
	}
}
