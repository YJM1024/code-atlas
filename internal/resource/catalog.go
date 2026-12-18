package resource

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

var (
	ErrNotConfigured = errors.New("未配置服务目录")
	ErrUnsupported   = errors.New("目录不支持此次查询")
	ErrNoMatch       = errors.New("目录无匹配")
	ErrCatalog       = errors.New("服务目录不可用或格式无效")
)

type Lookup struct {
	Protocol string `json:"protocol,omitempty"`
	Service  string `json:"service,omitempty"`
	Method   string `json:"method,omitempty"`
	Path     string `json:"path,omitempty"`
	Version  string `json:"version,omitempty"`
	Topic    string `json:"topic,omitempty"`
	Event    string `json:"event,omitempty"`
	Consumer string `json:"consumer,omitempty"`
	Entry    string `json:"entry,omitempty"`
}
type Service struct {
	ID          string   `json:"service_id"`
	Repo        string   `json:"repository_id"`
	Description string   `json:"description,omitempty"`
	Environment string   `json:"environment,omitempty"`
	Version     string   `json:"version,omitempty"`
	Endpoints   []Lookup `json:"endpoints,omitempty"`
	Calls       []Lookup `json:"calls,omitempty"`
}
type Candidate struct {
	ServiceID, RepositoryID, Direction, Environment, Version, Origin, Reason string
	Match                                                                    Lookup
	Missing                                                                  []string
}
type Page[T any] struct {
	Items []T
	Next  int
}

func paginate[T any](items []T, cursor int) (Page[T], error) {
	if cursor < 0 || cursor > len(items) {
		return Page[T]{}, ErrVersion
	}
	p := Page[T]{Items: items[cursor:]}
	if len(p.Items) > 64 {
		p.Items = p.Items[:64]
		p.Next = cursor + 64
	}
	return p, nil
}

type ServiceCatalogAdapter interface {
	TestConnection(context.Context) (string, error)
	GetCapabilities() []string
	ListServices(context.Context, string, int) (Page[Service], error)
	GetService(context.Context, string) (Service, error)
	ResolveService(context.Context, string) ([]Candidate, error)
	ResolveEndpoint(context.Context, Lookup) ([]Candidate, error)
	FindCallers(context.Context, Lookup) ([]Candidate, error)
	FindDependencies(context.Context, string) ([]Candidate, error)
	ListEndpoints(context.Context, string, int) (Page[Lookup], error)
}
type FileServiceCatalogAdapter struct {
	digest   string
	services []Service
	scope    map[string]bool
}

var _ ServiceCatalogAdapter = (*FileServiceCatalogAdapter)(nil)

// OpenCatalog receives an administrator-selected path. Read once to pin the
// exact bytes for this run. An empty array is a configured empty directory.
func OpenCatalog(path string, repos []Repo) (*FileServiceCatalogAdapter, error) {
	if path == "" {
		return nil, ErrNotConfigured
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrCatalog
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, ErrCatalog
	}
	return ParseCatalog(data, repos)
}
func ParseCatalog(data []byte, repos []Repo) (*FileServiceCatalogAdapter, error) {
	if data == nil {
		return nil, ErrNotConfigured
	}
	if len(data) > maxFile {
		return nil, ErrLimit
	}
	c := &FileServiceCatalogAdapter{digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data)), scope: map[string]bool{}}
	for _, r := range repos {
		c.scope[r.ID] = true
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&c.services) != nil || d.Decode(new(any)) != io.EOF || c.services == nil {
		return nil, ErrCatalog
	}
	for _, s := range c.services {
		if s.ID == "" || s.Repo == "" {
			return nil, ErrCatalog
		}
	}
	return c, nil
}
func (c *FileServiceCatalogAdapter) TestConnection(ctx context.Context) (string, error) {
	return c.digest, ctx.Err()
}
func (*FileServiceCatalogAdapter) GetCapabilities() []string {
	return []string{"http", "grpc", "thrift", "message", "forward", "reverse", "pagination"}
}
func (c *FileServiceCatalogAdapter) access(ctx context.Context, s Service) error {
	if !c.scope[s.Repo] {
		return ErrDenied
	}
	return permit(ctx, s.Repo)
}
func (c *FileServiceCatalogAdapter) ListServices(ctx context.Context, filter string, cursor int) (Page[Service], error) {
	if err := ctx.Err(); err != nil {
		return Page[Service]{}, err
	}
	var services []Service
	for _, s := range c.services {
		if c.access(ctx, s) == nil && strings.Contains(s.ID, filter) {
			s.Endpoints = append([]Lookup(nil), s.Endpoints...)
			s.Calls = append([]Lookup(nil), s.Calls...)
			services = append(services, s)
		}
	}
	return paginate(services, cursor)
}
func (c *FileServiceCatalogAdapter) GetService(ctx context.Context, id string) (Service, error) {
	var result Service
	for _, s := range c.services {
		if s.ID != id {
			continue
		}
		if err := c.access(ctx, s); err != nil {
			return Service{}, err
		}
		if result.ID != "" {
			return Service{}, errors.New("服务登记不唯一，请按候选消歧")
		}
		result = s
	}
	if result.ID == "" {
		return Service{}, ErrNoMatch
	}
	result.Endpoints = append([]Lookup(nil), result.Endpoints...)
	result.Calls = append([]Lookup(nil), result.Calls...)
	return result, nil
}
func (c *FileServiceCatalogAdapter) ListEndpoints(ctx context.Context, id string, cursor int) (Page[Lookup], error) {
	s, err := c.GetService(ctx, id)
	if err != nil {
		return Page[Lookup]{}, err
	}
	return paginate(s.Endpoints, cursor)
}
func match(q, e Lookup) (bool, []string) {
	count := 0
	var gaps []string
	for _, f := range [][3]string{
		{"protocol", strings.ToLower(q.Protocol), strings.ToLower(e.Protocol)},
		{"service", q.Service, e.Service}, {"method", q.Method, e.Method}, {"path", q.Path, e.Path}, {"version", q.Version, e.Version},
		{"topic", q.Topic, e.Topic}, {"event", q.Event, e.Event}, {"consumer", q.Consumer, e.Consumer},
	} {
		if f[1] != "" && f[2] != "" {
			if f[1] != f[2] {
				return false, nil
			}
			count++
		} else if f[1] != f[2] {
			gaps = append(gaps, f[0])
		}
	}
	return count > 0, gaps
}
func (c *FileServiceCatalogAdapter) lookup(ctx context.Context, id string, q Lookup, direction string) ([]Candidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	switch strings.ToLower(q.Protocol) {
	case "", "grpc", "http", "thrift", "message":
	default:
		return nil, ErrUnsupported
	}
	var found []Candidate
	var denied error
	for _, s := range c.services {
		if id != "" && s.ID != id {
			continue
		}
		endpoints := s.Endpoints
		switch direction {
		case "caller", "dependency":
			endpoints = s.Calls
		case "service":
			endpoints = []Lookup{{}}
		}
		for _, e := range endpoints {
			ok, gaps := match(q, e)
			if !ok && id == "" {
				continue
			}
			if err := c.access(ctx, s); err != nil {
				denied = err
				continue
			}
			reason := "按已知接口字段匹配，待核验代码绑定"
			if id != "" {
				reason = "按服务标识匹配，待核验代码绑定"
			}
			found = append(found, Candidate{s.ID, s.Repo, direction, s.Environment, s.Version, c.digest, reason, e, gaps})
		}
	}
	if denied != nil {
		return found, denied
	}
	if len(found) == 0 {
		return nil, ErrNoMatch
	}
	return found, nil
}
func (c *FileServiceCatalogAdapter) ResolveService(ctx context.Context, id string) ([]Candidate, error) {
	return c.lookup(ctx, id, Lookup{}, "service")
}
func (c *FileServiceCatalogAdapter) ResolveEndpoint(ctx context.Context, q Lookup) ([]Candidate, error) {
	return c.lookup(ctx, "", q, "provider")
}
func (c *FileServiceCatalogAdapter) FindCallers(ctx context.Context, q Lookup) ([]Candidate, error) {
	return c.lookup(ctx, "", q, "caller")
}
func (c *FileServiceCatalogAdapter) FindDependencies(ctx context.Context, id string) ([]Candidate, error) {
	return c.lookup(ctx, id, Lookup{}, "dependency")
}

// Candidates is the compact interface used by the analyzer for an embedded
// catalog. These IDs are hints only. Never enlarge the supplied repo scope.
func Candidates(data []byte, repos []Repo, clue Lookup, reverse bool) ([]string, error) {
	c, err := ParseCatalog(data, repos)
	if err != nil {
		return nil, err
	}
	query := c.ResolveEndpoint
	if reverse {
		query = c.FindCallers
	}
	found, err := query(context.Background(), clue)
	seen := map[string]bool{}
	var ids []string
	for _, v := range found {
		if !seen[v.RepositoryID] {
			ids = append(ids, v.RepositoryID)
			seen[v.RepositoryID] = true
		}
	}
	sort.Strings(ids)
	return ids, err
}
