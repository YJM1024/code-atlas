package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func lanNetwork(addr string) (*net.IPNet, error) {
	host, port, err := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	if err != nil || port == "" || ip.To4() == nil || !ip.IsPrivate() {
		return nil, errors.New("请指定实际的私有 IPv4 地址和端口")
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, item := range addrs {
		if n, ok := item.(*net.IPNet); ok && n.IP.Equal(ip) {
			ones, _ := n.Mask.Size()
			if ones < 24 {
				n.Mask = net.CIDRMask(24, 32)
			}
			return n, nil
		}
	}
	return nil, errors.New("该地址未绑定到本机网卡")
}

func editorKey(dir string) (string, error) {
	path := filepath.Join(dir, "editor.key")
	key, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		buf := make([]byte, 20)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		key = []byte(hex.EncodeToString(buf))
		err = os.WriteFile(path, key, 0600)
	}
	if err != nil {
		return "", err
	}
	if len(key) < 32 {
		return "", errors.New("工作区访问令牌无效")
	}
	return string(key), nil
}

func certificate(dir string, ip net.IP) (tls.Certificate, error) {
	pub, priv := filepath.Join(dir, "lan.crt"), filepath.Join(dir, "lan.key")
	if pair, err := tls.LoadX509KeyPair(pub, priv); err == nil {
		leaf, e := x509.ParseCertificate(pair.Certificate[0])
		if e == nil && leaf.VerifyHostname(ip.String()) == nil && time.Until(leaf.NotAfter) > 24*time.Hour {
			return pair, nil
		}
	}
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Code Atlas LAN"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(0, 3, 0), IPAddresses: []net.IP{ip}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &k.PublicKey, k)
	if err != nil {
		return tls.Certificate{}, err
	}
	secret, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err = os.WriteFile(priv, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: secret}), 0600); err != nil {
		return tls.Certificate{}, err
	}
	if err = os.WriteFile(pub, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.LoadX509KeyPair(pub, priv)
}

func lanHandler(next http.Handler, addr string, network *net.IPNet) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		origin := r.Header.Get("Origin")
		if err != nil || !network.Contains(net.ParseIP(host)) || r.TLS == nil || r.Host != addr || origin != "" && origin != "https://"+addr {
			http.Error(w, "仅允许本局域网的同源请求", http.StatusForbidden)
			return
		}
		req := r.Clone(r.Context())
		req.Host = "localhost"
		req.Header.Del("Origin")
		next.ServeHTTP(w, req)
	})
}
func serveLAN(addr, dir string, handler http.Handler) (*http.Server, error) {
	network, err := lanNetwork(addr)
	if err != nil {
		return nil, err
	}
	pair, err := certificate(dir, network.IP)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	ln, err := tls.Listen("tcp4", addr, cfg)
	if err != nil {
		return nil, err
	}
	server := &http.Server{Handler: lanHandler(handler, addr, network), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 4 * time.Minute, IdleTimeout: 60 * time.Second}
	fmt.Fprintf(os.Stderr, "LAN https://%s · SHA-256 %x\n", addr, sha256.Sum256(pair.Certificate[0]))
	go func() {
		if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	return server, nil
}
