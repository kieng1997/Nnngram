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
	for _, link := range []string{
		"hy2://test@[::1]:51001-51050,52000/?sni=example.org",
		"hysteria2://test@example.org:51000?\nsni=example.org&insecure=1&pinSHA256=" + strings.Repeat("ab", 32) +
			"&mport=51001-51050,52000#node",
	} {
		parsed, err := Parse(link)
		if err != nil || parsed.hopPorts != "51001-51050,52000" {
			t.Fatalf("port hopping: %v", err)
		}
		session, err := startProfile(parsed)
		if err != nil {
			t.Fatal(err)
		}
		session.Close()
	}
	for _, suffix := range []string{
		":0", ":65536", ":90-80", "?insecure=1", "?pinSHA256=bad", "?sni=a&sni=b",
		"?obfs=salamander", "?obfs=other", "?obfs-password=p", "?mport=90-80",
		"?mport=", "?mport=0", "?mport=1-65536", "?mport=1,,2", "?mport=1-65535,1-65535",
		":80-90?mport=91", "?mport=80&mport=90", "?insecure=1&pinSHA256=bad",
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
	// Only the hop target listens; ignoring mport must fail even on the first packet.
	for _, endpoint := range []string{
		fmt.Sprintf("%d/?", port),
		fmt.Sprintf("1/?mport=%d-%d&insecure=1&", port, port),
	} {
		link := fmt.Sprintf("hy2://user:p%%40ss@127.0.0.1:%ssni=example.org&pinSHA256=%x",
			endpoint, sha256.Sum256(cert.Certificate[0]))
		session, err := Start(link + "&obfs=salamander&obfs-password=test-mask")
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		socksRoundTrip(t, session, echoServer(t))
	}
}
