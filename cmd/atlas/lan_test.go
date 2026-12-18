package main

import (
	"bytes"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLANIsolation(t *testing.T) {
	const host = "192.168.17.10:8443"
	_, subnet, _ := net.ParseCIDR("192.168.17.0/24")
	handler := lanHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "localhost" || r.Header.Get("Origin") != "" {
			t.Fatal("未通过绑定检查")
		}
		w.WriteHeader(204)
	}), host, subnet)
	for _, tc := range []struct {
		addr, url, origin string
		status            int
	}{
		{"192.168.17.3:5555", "https://" + host, "https://" + host, 204},
		{"192.168.17.3:5555", "https://" + host, "", 204},
		{"192.168.17.3:5555", "http://" + host, "", 403},
		{"192.168.17.3:5555", "https://invalid.test", "", 403},
		{"192.168.17.3:5555", "https://" + host, "https://invalid.test", 403},
		{"192.168.18.3:5555", "https://" + host, "", 403},
	} {
		r := httptest.NewRequest("GET", tc.url, nil)
		r.RemoteAddr = tc.addr
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(tc, w.Code)
		}
	}
	if _, err := lanNetwork("0.0.0.0:8443"); err == nil {
		t.Fatal("禁止通配地址")
	}
	dir := t.TempDir()
	ip := net.ParseIP("192.168.17.10")
	a, err := certificate(dir, ip)
	if err != nil {
		t.Fatal(err)
	}
	b, err := certificate(dir, ip)
	if err != nil || !bytes.Equal(a.Certificate[0], b.Certificate[0]) {
		t.Fatal("证书未复用")
	}
	leaf, err := x509.ParseCertificate(b.Certificate[0])
	if err != nil || leaf.VerifyHostname(ip.String()) != nil {
		t.Fatal("证书 IP 错误")
	}
	token, err := editorKey(dir)
	if err != nil || len(token) < 32 {
		t.Fatal("登录凭据错误")
	}
	for _, file := range []string{"editor.key", "lan.key"} {
		if st, err := os.Stat(filepath.Join(dir, file)); err != nil || st.Mode().Perm()&0077 != 0 {
			t.Fatal("权限错误")
		}
	}
}
