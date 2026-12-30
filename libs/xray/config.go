package xraybridge

import (
	"encoding/json"
	"errors"
)

var errConfig = errors.New("xraybridge: failed to build config")

// buildConfig renders the Xray JSON config: a loopback SOCKS inbound with
// credentials plus one outbound for the parsed profile. UDP stays off.
func buildConfig(p *Profile, port int, user, pass string) ([]byte, error) {
	outbound, err := buildOutbound(p)
	if err != nil {
		return nil, err
	}

	cfg := map[string]any{
		// "none" keeps the core from writing connection details to logcat.
		"log": map[string]any{"loglevel": "none"},
		"inbounds": []any{
			map[string]any{
				"listen":   "127.0.0.1",
				"port":     port,
				"protocol": "socks",
				"settings": map[string]any{
					"auth":     "password",
					"accounts": []any{map[string]any{"user": user, "pass": pass}},
					"udp":      false,
				},
				"tag": "nnn-socks-in",
			},
		},
		"outbounds": []any{outbound},
	}
	return json.Marshal(cfg)
}

func buildOutbound(p *Profile) (map[string]any, error) {
	switch p.protocol {
	case "hysteria2":
		tls := map[string]any{"alpn": []string{"h3"}}
		if p.sni != "" {
			tls["serverName"] = p.sni
		}
		if p.pinSHA256 != "" {
			tls["pinnedPeerCertSha256"] = p.pinSHA256
		}
		stream := map[string]any{
			"network":          "hysteria",
			"security":         "tls",
			"tlsSettings":      tls,
			"hysteriaSettings": map[string]any{"version": 2, "auth": p.password},
		}
		masks := []any{}
		if p.salamander != "" {
			masks = append(masks, map[string]any{
				"type":     "salamander",
				"settings": map[string]any{"password": p.salamander},
			})
		}
		// Xray reverses the mask list and requires the UDP dialer to run first.
		if p.hopPorts != "" {
			masks = append(masks, map[string]any{
				"type":     "udphop",
				"settings": map[string]any{"mode": "intervalRemote", "remotePorts": p.hopPorts},
			})
		}
		if len(masks) > 0 {
			stream["finalmask"] = map[string]any{"udp": masks}
		}
		return map[string]any{
			"protocol":       "hysteria",
			"settings":       map[string]any{"version": 2, "address": p.address, "port": p.port},
			"streamSettings": stream,
			"tag":            "nnn-proxy",
		}, nil
	case "shadowsocks":
		return map[string]any{
			"protocol": "shadowsocks",
			"settings": map[string]any{
				"address":  p.address,
				"port":     p.port,
				"method":   p.method,
				"password": p.password,
			},
			"streamSettings": map[string]any{"network": "tcp"},
			"tag":            "nnn-proxy",
		}, nil
	case "vmess":
		stream := map[string]any{"network": p.transport}
		if p.transport == "ws" {
			ws := map[string]any{"path": p.path}
			if p.host != "" {
				ws["headers"] = map[string]any{"Host": p.host}
			}
			stream["wsSettings"] = ws
		}
		if p.tls {
			tls := map[string]any{}
			if p.sni != "" {
				tls["serverName"] = p.sni
			}
			if len(p.alpn) > 0 {
				tls["alpn"] = p.alpn
			}
			stream["security"] = "tls"
			stream["tlsSettings"] = tls
		} else {
			stream["security"] = "none"
		}
		return map[string]any{
			"protocol": "vmess",
			"settings": map[string]any{
				"address":  p.address,
				"port":     p.port,
				"id":       p.uuid,
				"security": p.security,
			},
			"streamSettings": stream,
			"tag":            "nnn-proxy",
		}, nil
	case "vless":
		stream := map[string]any{"network": p.transport}
		if p.transport == "ws" {
			ws := map[string]any{"path": p.path}
			if p.host != "" {
				ws["headers"] = map[string]any{"Host": p.host}
			}
			stream["wsSettings"] = ws
		}
		settings := map[string]any{
			"address":    p.address,
			"port":       p.port,
			"id":         p.uuid,
			"encryption": "none",
		}
		if p.flow != "" {
			settings["flow"] = p.flow
		}
		switch {
		case p.reality:
			// The pinned core's REALITY client has no ALPN field; the parser
			// already rejects alpn for REALITY, so nothing is emitted here.
			r := map[string]any{
				"serverName":  p.sni,
				"publicKey":   p.publicKey,
				"shortId":     p.shortID,
				"fingerprint": p.fingerprint,
				"spiderX":     p.spiderX,
			}
			stream["security"] = "reality"
			stream["realitySettings"] = r
		case p.tls:
			t := map[string]any{}
			if p.sni != "" {
				t["serverName"] = p.sni
			}
			if len(p.alpn) > 0 {
				t["alpn"] = p.alpn
			}
			if p.fingerprint != "" {
				t["fingerprint"] = p.fingerprint
			}
			stream["security"] = "tls"
			stream["tlsSettings"] = t
		default:
			stream["security"] = "none"
		}
		return map[string]any{
			"protocol":       "vless",
			"settings":       settings,
			"streamSettings": stream,
			"tag":            "nnn-proxy",
		}, nil
	}
	return nil, errConfig
}
