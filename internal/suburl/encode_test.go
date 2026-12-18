package suburl

import (
	"testing"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

func TestEncodeOutboundRoundTripsProtocols(t *testing.T) {
	cases := []configgen.Outbound{
		{
			Name: "Tokyo IEPL 01", Protocol: "vless", Address: "tyo.example.com", Port: 443,
			Secret: "11111111-2222-3333-4444-555555555555", Flow: "xtls-rprx-vision",
			Security: "reality", SNI: "www.microsoft.com", Fingerprint: "chrome", PublicKey: "TESTPUBKEY", ShortID: "01ab",
		},
		{
			Name: "London WS", Protocol: "vmess", Address: "lon.example.com", Port: 443,
			Secret: "11111111-2222-3333-4444-555555555555", Network: "ws", Path: "/ws", Host: "cdn.example.com", Security: "tls", SNI: "cdn.example.com",
		},
		{
			Name: "Singapore Trojan", Protocol: "trojan", Address: "sgp.example.com", Port: 8443,
			Secret: "trojan-secret", Network: "grpc", Service: "grpc-svc", Security: "tls", SNI: "sgp.example.com",
		},
		{
			Name: "Seoul SS", Protocol: "shadowsocks", Address: "sel.example.com", Port: 9001,
			Secret: "ss-password", Method: "aes-256-gcm",
		},
		{
			Name: "LA HY2", Protocol: "hysteria2", Address: "lax.example.com", Port: 8443,
			Secret: "hy2-auth-token", SNI: "lax.example.com",
		},
	}

	for _, tc := range cases {
		link, err := EncodeOutbound(tc)
		if err != nil {
			t.Fatalf("EncodeOutbound(%s): %v", tc.Protocol, err)
		}
		parsed := ParseText(link)
		if len(parsed.Diagnostics) > 0 || len(parsed.Profiles) != 1 {
			t.Fatalf("round-trip ParseText(%q) failed: profiles=%d diags=%+v", link, len(parsed.Profiles), parsed.Diagnostics)
		}
		got := parsed.Profiles[0]
		if got.Name != tc.Name || got.Address != tc.Address || got.Port != tc.Port {
			t.Fatalf("round-trip mismatch: got=%+v want=%+v", got, tc)
		}
	}
}
