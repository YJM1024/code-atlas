package analysis

import (
	"go/parser"
	gotoken "go/token"
	"path"
	"regexp"
	"strings"

	"codeatlas/internal/resource"
)

var (
	protoPackage    = regexp.MustCompile(`\bpackage\s+([\w.]+)\s*;`)
	rpcFullName     = regexp.MustCompile(`^"/([A-Za-z_]\w*(?:\.\w+)*)/([A-Za-z_]\w*)"$`)
	rpcServiceName  = regexp.MustCompile(`^"[A-Za-z_]\w*(?:\.\w+)*"$`)
	rpcRegistration = regexp.MustCompile(`^Register([A-Za-z_]\w*)Server$`)
	rpcVersion      = regexp.MustCompile(`(?:^|[/.])(v[0-9]+)(?:[/.]|$)`)
)

type rpcContracts struct {
	clients, servers []contractSite
	registered       map[string][]rpcBinding
	packages         map[string]map[string]bool
}

func newRPCContracts() *rpcContracts {
	return &rpcContracts{registered: map[string][]rpcBinding{}, packages: map[string]map[string]bool{}}
}

type rpcBinding struct {
	importPath string
	at         Step
}

func rpcSite(f file, t token, service, method string, client bool) contractSite {
	ep := endpoint{resource.Lookup{Protocol: "grpc", Service: service, Method: method}, client}
	return contractSite{endpoint: ep, at: Step{File: f.name, Function: method, Line: t.line, End: t.line, Kind: "binding"}}
}

func rpcImports(f file) map[string]rpcBinding {
	imports := map[string]rpcBinding{}
	fs := gotoken.NewFileSet()
	parsed, err := parser.ParseFile(fs, f.name, f.body, parser.ImportsOnly)
	if err != nil {
		return imports
	}
	for _, spec := range parsed.Imports {
		p := strings.Trim(spec.Path.Value, "\"`")
		alias := path.Base(p)
		if spec.Name != nil {
			alias = spec.Name.Name
		}
		imports[alias] = rpcBinding{importPath: p, at: Step{File: f.name, Line: fs.PositionFor(spec.Pos(), false).Line}}
	}
	return imports
}

// The method argument follows the context (and, for streams, a descriptor).
// Skip complete argument expressions, including indexing and nested calls.
func rpcMethodArg(ts tokens, open int, stream bool) int {
	end := ts[open].mate
	skip := 1
	if stream {
		skip++
	}
	for i := open + 1; i < end; i++ {
		if skip == 0 {
			if i+1 == end || ts.at(i+1) == "," {
				return i
			}
			break
		}
		if ts.at(i) == "," {
			skip--
		}
		if ts[i].mate > i {
			i = ts[i].mate
		}
	}
	return -1
}

func (g *rpcContracts) scan(f file) {
	if !strings.Contains(f.body, ".Invoke") && !strings.Contains(f.body, ".NewStream") && !strings.Contains(f.body, "Register") && !strings.Contains(f.body, "ServiceDesc") {
		return
	}
	_, ts := lex(f.name, f.body)
	names := map[string]token{}
	imports := rpcImports(f)
	for i, t := range ts {
		if strings.HasSuffix(t.text, "_FullMethodName") && ts.at(i+1) == "=" && rpcFullName.MatchString(ts.at(i+2)) && ts.at(i+3) != "+" {
			names[t.text] = ts[i+2]
		}
	}
	for i, t := range ts {
		stream := t.text == "NewStream"
		if (t.text == "Invoke" || stream) && ts.at(i-1) == "." && ts.at(i+1) == "(" {
			k := rpcMethodArg(ts, i+1, stream)
			if k < 0 {
				continue
			}
			full := ts[k]
			if v, ok := names[full.text]; ok {
				full = v
			}
			if m := rpcFullName.FindStringSubmatch(full.text); m != nil {
				site := rpcSite(f, t, m[1], m[2], true)
				site.stream = stream
				site.at.Line = min(t.line, full.line)
				site.at.End = max(ts[k].line, full.line)
				g.clients = append(g.clients, site)
			}
		}
		if strings.HasPrefix(t.text, "Register") && ts.at(i-1) != "func" && ts.at(i+1) == "(" && ts[i+1].mate > i+3 {
			if match := rpcRegistration.FindStringSubmatch(t.text); match != nil {
				short := match[1]
				var binding rpcBinding
				if ts.at(i-1) == "." {
					binding = imports[ts.at(i-2)]
				}
				if binding.at.Line == 0 {
					binding.at = Step{File: f.name, Line: t.line}
				}
				binding.at.End = ts[ts[i+1].mate].line
				g.registered[short] = append(g.registered[short], binding)
			}
		}
		if t.text == "ServiceDesc" && ts.at(i-1) == "." && ts.at(i+1) == "{" && ts[i+1].mate > i {
			g.descriptor(f, ts, i+1)
			i = ts[i+1].mate
		}
	}
}

// Limit methods to the enclosing descriptor. A second same-named service
// in another package makes an unqualified registration ambiguous.
func (g *rpcContracts) descriptor(f file, ts tokens, open int) {
	end := ts[open].mate
	service := ""
	var methods []token
	serviceLine := 0
	streams := map[int]bool{}
	handlerLines := map[int]int{}
	for i := open + 1; i < end; i++ {
		if ts.at(i) == "ServiceName" && ts.at(i+1) == ":" && rpcServiceName.MatchString(ts.at(i+2)) && (ts.at(i+3) == "," || i+3 == end) {
			service = strings.Trim(ts.at(i+2), "\"")
			serviceLine = ts[i].line
		}
		if (ts.at(i) == "MethodName" || ts.at(i) == "StreamName") && ts.at(i+1) == ":" && rpcServiceName.MatchString(ts.at(i+2)) && ts.at(i+3) == "," && ts.at(i+4) == "Handler" && ts.at(i+5) == ":" && ident(ts.at(i+6)) && ts.at(i+6) != "nil" {
			methods = append(methods, ts[i+2])
			handlerLines[ts[i+2].pos] = ts[i+6].line
			streams[ts[i+2].pos] = ts.at(i) == "StreamName"
		}
	}
	if service == "" {
		return
	}
	short := service[strings.LastIndex(service, ".")+1:]
	if g.packages[short] == nil {
		g.packages[short] = map[string]bool{}
	}
	g.packages[short][service] = true
	for _, method := range methods {
		site := rpcSite(f, method, service, strings.Trim(method.text, "\""), false)
		site.stream = streams[method.pos]
		site.at.Line = min(serviceLine, method.line)
		site.at.End = max(serviceLine, handlerLines[method.pos])
		g.servers = append(g.servers, site)
	}
}
func (g *rpcContracts) finish(c *contractIndex) {
	for _, s := range g.clients {
		c.insert(s)
	}
	for _, s := range g.servers {
		short := s.Service[strings.LastIndex(s.Service, ".")+1:]
		if len(g.packages[short]) != 1 {
			continue
		}
		for _, binding := range g.registered[short] {
			if binding.importPath != "" {
				pkg := strings.TrimSuffix(s.Service, "."+short)
				if v := rpcVersion.FindStringSubmatch(binding.importPath); v != nil {
					// Matching only a version cannot distinguish unrelated
					// services with the same short name in different packages.
					parts := strings.Split(pkg, ".")
					if len(parts) < 2 || parts[len(parts)-1] != v[1] ||
						!strings.HasSuffix("/"+strings.ReplaceAll(binding.importPath, ".", "/"), "/"+strings.Join(parts[len(parts)-2:], "/")) {
						continue
					}
				}
			}
			s.witness = binding.at
			c.insert(s)
		}
	}
}
