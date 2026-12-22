package suburl

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

func TestEncodeOutboundRoundTripsProtocols(t *testing.T) {
	cases := []configgen.Outbound{
		{
			Name: "Tokyo IEPL 01", Protocol: "vless", Address: "tyo.example.com", Port: 443,
			Secret: "11111111-2222-3333-4444-555555555555", Flow: "xtls-rprx-vision",
			Encryption: "mlkem768x25519plus.native.0rtt.TESTKEY",
			Network:    "httpupgrade", Path: "/hu", Host: "cdn.example.com",
			Security: "reality", SNI: "www.microsoft.com", Fingerprint: "chrome",
			PublicKey: "TESTPUBKEY", ShortID: "01ab",
			Mldsa65Verify: "MLDSA65KEY", ECHConfigList: "ECHB64", PinnedPeerCertSHA256: "PIN256",
			VerifyPeerCertByName: "cert.example.com",
			FinalMask:            "noise", FinalMaskParam: "16-64", DialerProxy: "hop-1",
		},
		{
			Name: "London WS", Protocol: "vmess", Address: "lon.example.com", Port: 443,
			Secret: "11111111-2222-3333-4444-555555555555", Network: "ws", Path: "/ws", Host: "cdn.example.com", Security: "tls", SNI: "cdn.example.com",
		},
		{
			Name: "Singapore Trojan", Protocol: "trojan", Address: "sgp.example.com", Port: 8443,
			Secret: "trojan-secret", Network: "grpc", Service: "grpc-svc", Security: "tls", SNI: "sgp.example.com",
			ECHConfigList: "ECHTR", PinnedPeerCertSHA256: "PINTR", FinalMask: "header-dtls",
		},
		{
			Name: "Seoul SS", Protocol: "shadowsocks", Address: "sel.example.com", Port: 9001,
			Secret: "ss-password", Method: "aes-256-gcm",
		},
		{
			Name: "LA HY2", Protocol: "hysteria2", Address: "lax.example.com", Port: 8443,
			Secret: "hy2-auth-token", Security: "tls", SNI: "lax.example.com",
			PinnedPeerCertSHA256: "HY2PIN", ECHConfigList: "HY2ECH", FinalMask: "salamander", FinalMaskParam: "obfs",
		},
		{
			Name: "WG Warp", Protocol: "wireguard", Address: "engage.cloudflareclient.com", Port: 2408,
			Secret: "WG_PRIV_KEY", PeerPublicKey: "WG_PEER_PUB", PreSharedKey: "WG_PSK",
			LocalAddress: []string{"172.16.0.2/32", "2606:4700:110::2/128"}, MTU: 1280, Reserved: []byte{7, 8, 9},
		},
		{
			Name: "MASQUE Edge", Protocol: "masque", Address: "mq.example.com", Port: 443,
			Username: "u", Secret: "p", Host: "cdn.example.com", SNI: "mq.example.com", Path: "/masque",
			PeerPublicKey: "MQ_PUB", LocalAddress: []string{"10.9.0.2/32"}, MTU: 1350,
		},
		{
			Name: "SOCKS5 Corp", Protocol: "socks", Address: "s5.example.com", Port: 1080,
			Username: "alice", Secret: "pw",
		},
		{
			Name: "HTTP Plain", Protocol: "http", Address: "proxy.example.com", Port: 8080,
			Username: "bob", Secret: "pw2",
		},
		{
			Name: "HTTPS Secure", Protocol: "http", Address: "secure.example.com", Port: 8443,
			Username: "carol", Secret: "pw3", Security: "tls", SNI: "secure.example.com",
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
		var gotOut configgen.Outbound
		if err := json.Unmarshal(got.RawOutbound, &gotOut); err != nil {
			t.Fatalf("unmarshal round-trip RawOutbound: %v", err)
		}
		if !reflect.DeepEqual(gotOut, tc) {
			t.Fatalf("round-trip outbound mismatch for %s:\ngot:  %+v\nwant: %+v\nlink: %s", tc.Name, gotOut, tc, link)
		}
	}
}
