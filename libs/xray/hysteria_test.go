package xraybridge

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"
)

func TestParseHysteria2(t *testing.T) {
	profile, err := Parse("hysteria2://user:p%40ss+1@[::1]/?sni=example.org&insecure=0#node")
	if err != nil {
		t.Fatal(err)
	}
	if profile.Address() != "::1" || profile.Port() != 443 || profile.password != "user:p@ss+1" {
		t.Fatal("wrong endpoint or auth")
	}
	if profile.Protocol() != "hysteria2" || !profile.TLS() || profile.sni != "example.org" {
		t.Fatal("wrong protocol or TLS settings")
	}
	for _, suffix := range []string{
		":0", ":65536", ":80-90", "?insecure=1", "?pinSHA256=bad", "?sni=a&sni=b",
		"?obfs=salamander", "?obfs=other", "?obfs-password=p", "?mport=80-90",
	} {
		_, err := Parse("hy2://secret@example.org" + suffix)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("invalid link accepted or credentials leaked for %s", suffix)
		}
	}
}

func TestSessionHysteria2(t *testing.T) {
	cert := generateTLSCert(t, "example.org")
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	pemLines := func(kind string, data []byte) []string {
		encoded := pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: data})
		return strings.Split(string(encoded), "\n")
	}
	port := startTestServer(t, map[string]any{
		"inbounds": map[string]any{
			"protocol": "hysteria",
			"settings": map[string]any{"version": 2, "users": []any{map[string]any{"auth": "user:p@ss"}}},
			"streamSettings": map[string]any{
				"network":  "hysteria",
				"security": "tls",
				"tlsSettings": map[string]any{
					"alpn": []string{"h3"},
					"certificates": []any{map[string]any{
						"certificate": pemLines("CERTIFICATE", cert.Certificate[0]),
						"key":         pemLines("PRIVATE KEY", key),
					}},
				},
				"hysteriaSettings": map[string]any{"version": 2},
				"finalmask": map[string]any{"udp": []any{map[string]any{
					"type": "salamander", "settings": map[string]any{"password": "test-mask"},
				}}},
			},
		},
		"outbounds": freedomOutbound(),
	})
	link := fmt.Sprintf("hy2://user:p%%40ss@127.0.0.1:%d/?sni=example.org&pinSHA256=%x",
		port, sha256.Sum256(cert.Certificate[0]))
	session, err := Start(link + "&obfs=salamander&obfs-password=test-mask")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	socksRoundTrip(t, session, echoServer(t))
}
