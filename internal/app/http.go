package app

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func tokenOK(provided, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(provided), []byte("Bearer "+want)) == 1
}
func Local(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return host == "localhost" || net.ParseIP(host).IsLoopback()
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	respond(w, status, map[string]string{"error": msg})
}

func (s *Store) Handler(dist, editorToken string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		st := s.db.State
		data := map[string]any{"status": "ok", "format": s.db.Format, "seq": st.Seq, "active": len(s.slots), "capacity": cap(s.slots), "scenarios": len(st.Scenarios), "checks": len(st.Checks)}
		s.mu.Unlock()
		respond(w, 200, data)
	})
	mux.HandleFunc("GET /api/facts/{scenario}/{fact}", func(w http.ResponseWriter, r *http.Request) {
		st := s.State(0)
		if sc := st.scenario(r.PathValue("scenario")); sc != nil {
			if f := sc.fact(r.PathValue("fact")); f != nil {
				if f.Digest == "" {
					fail(w, 403, "当前身份无法导出该事实")
					return
				}
				w.Header().Set("Content-Disposition", `attachment; filename="`+f.ID+`.json"`)
				respond(w, 200, f)
				return
			}
		}
		fail(w, 404, "事实不存在")
	})
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		since, _ := strconv.Atoi(r.URL.Query().Get("since"))
		respond(w, 200, s.State(since))
	})
	mux.HandleFunc("POST /api/action", func(w http.ResponseWriter, r *http.Request) {
		input, err := LimitRead(r.Body, 128<<10)
		if err != nil {
			fail(w, 413, err.Error())
			return
		}
		dec := json.NewDecoder(bytes.NewReader(input))
		dec.DisallowUnknownFields()
		var action Action
		if err = dec.Decode(&action); err != nil || dec.Decode(new(any)) != io.EOF {
			fail(w, 400, "请求格式无效")
			return
		}
		reply, err := s.Apply(r.Context(), action, r.Header.Get("X-Atlas-Client"), tokenOK(r.Header.Get("Authorization"), s.owner))
		if err != nil {
			status := 400
			if errors.Is(err, errDenied) {
				status = 403
			} else if errors.Is(err, errConflict) {
				status = 409
			}
			fail(w, status, err.Error())
			return
		}
		respond(w, 200, reply)
	})
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "未知接口或方法") })
	files := http.FileServer(http.Dir(dist))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && !strings.HasPrefix(r.URL.Path, "/assets/") && r.URL.Path != "/favicon.svg" && r.URL.Path != "/favicon.ico" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/" {
			if _, err := os.Stat(filepath.Join(dist, "index.html")); err != nil {
				http.Error(w, "请先构建 web/dist 或通过 CLI 访问", 503)
				return
			}
		}
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !Local(r.Host) {
			fail(w, 403, "仅支持本机工作区")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			client := r.Header.Get("X-Atlas-Client")
			if client != "web" && client != "cli" {
				fail(w, 403, "请选择网站或 CLI 入口")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !Local(u.Host) || (u.Scheme != "http" && u.Scheme != "https") {
					fail(w, 403, "来源不受信任")
					return
				}
			}
			auth := r.Header.Get("Authorization")
			if editorToken != "" && !tokenOK(auth, editorToken) && !tokenOK(auth, s.owner) {
				fail(w, 401, "工作区访问密钥无效")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
