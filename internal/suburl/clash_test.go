package suburl

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sbgayhub/vray/internal/core/configgen"
)

const clashFixture = `mixed-port: 7890
proxies:
  - {name: Tokyo, type: vless, server: jp.example.com, port: 443, uuid: 11111111-2222-3333-4444-555555555555, tls: true, flow: xtls-rprx-vision, skip-cert-verify: true, servername: cert.example.com}
  - {name: Osaka, type: hysteria2, server: osaka.example.com, port: 8443, password: secret, sni: hy.example.com, skip-cert-verify: true}
proxy-groups:
  - {name: Main, type: select, proxies: [Auto, Tokyo, DIRECT]}
  - {name: Auto, type: url-test, proxies: [Tokyo, Osaka], url: 'https://example.com/check', interval: 300}
rules:
  - MATCH,Main
`

func TestClashPreservesNodesGroupsAndTLS(t *testing.T) {
	result := ParseText(clashFixture)
	if len(result.Profiles) != 2 || len(result.Groups) != 2 || len(result.Diagnostics) != 0 {
		t.Fatalf("unexpected parse: nodes=%d groups=%d diagnostics=%v", len(result.Profiles), len(result.Groups), result.Diagnostics)
	}
	var node configgen.Outbound
	_ = json.Unmarshal(result.Profiles[0].RawOutbound, &node)
	if node.Security != "tls" || node.SNI != "cert.example.com" || node.Flow != "xtls-rprx-vision" || !node.AllowInsecure {
		t.Fatal("TLS or Vision settings were lost")
	}
	if result.Groups[0].Members[0] != "Auto" || result.Groups[1].Interval != 300 {
		t.Fatal("nested groups or interval were lost")
	}
}

func TestClashLegacyBooleanScalars(t *testing.T) {
	content := strings.ReplaceAll(clashFixture, ": true", ": yes")
	result := ParseText(content)
	if len(result.Profiles) != 2 || len(result.Diagnostics) != 0 {
		t.Fatalf("legacy YAML import: %d nodes, diagnostics=%v", len(result.Profiles), result.Diagnostics)
	}
	var node configgen.Outbound
	if err := json.Unmarshal(result.Profiles[0].RawOutbound, &node); err != nil {
		t.Fatal(err)
	}
	if node.Security != "tls" || !node.AllowInsecure {
		t.Fatal("legacy boolean scalars were not decoded")
	}
}

func TestInsecureAliasIsPreservedForCertificateMigration(t *testing.T) {
	for _, scheme := range []string{"vless", "trojan", "hysteria2"} {
		profile, err := parseLinkForTest(scheme + "://11111111-2222-3333-4444-555555555555@node.example.com:443?security=tls&insecure=1")
		if err != nil {
			t.Fatal(err)
		}
		var node configgen.Outbound
		_ = json.Unmarshal(profile.RawOutbound, &node)
		if !node.AllowInsecure {
			t.Fatalf("%s lost insecure flag", scheme)
		}
	}
}

// Clash 的 Hysteria2 obfs/obfs-password 与分享链接走同一套映射，
// 显式 vRay finalmask 参数优先，未知 obfs 必须产生诊断。
func TestClashHysteria2ObfsMapping(t *testing.T) {
	text := `proxies:
  - name: Salamander
    type: hysteria2
    server: hy.example.com
    port: 443
    password: auth
    sni: hy.example.com
    obfs: salamander
    obfs-password: obfs-secret
  - name: Plain
    type: hysteria2
    server: plain.example.com
    port: 443
    password: auth2
  - name: Explicit
    type: hysteria2
    server: explicit.example.com
    port: 443
    password: auth3
    obfs: salamander
    obfs-password: std
    finalmask: noise
    finalmaskParam: 16-64
  - name: Bad
    type: hysteria2
    server: bad.example.com
    port: 443
    password: auth4
    obfs: gecko
    obfs-password: x
`
	result := ParseText(text)
	if len(result.Profiles) != 3 || len(result.Diagnostics) != 1 {
		t.Fatalf("profiles=%d diagnostics=%+v, want 3 profiles and 1 diagnostic", len(result.Profiles), result.Diagnostics)
	}
	diag := result.Diagnostics[0]
	if diag.Line != 4 || diag.Field != "obfs" || !strings.Contains(diag.Message, "gecko") {
		t.Fatalf("diagnostic = %+v, want line 4 / field obfs / gecko", diag)
	}

	want := []struct {
		name      string
		secret    string
		wantMask  string
		wantParam string
	}{
		{name: "Salamander", secret: "auth", wantMask: "salamander", wantParam: "obfs-secret"},
		{name: "Plain", secret: "auth2", wantMask: "", wantParam: ""},
		{name: "Explicit", secret: "auth3", wantMask: "noise", wantParam: "16-64"},
	}
	for i, tc := range want {
		profile := result.Profiles[i]
		if profile.Name != tc.name || profile.SecretRef != tc.secret {
			t.Fatalf("profile[%d] = %s/%q, want %s/%q", i, profile.Name, profile.SecretRef, tc.name, tc.secret)
		}
		var got configgen.Outbound
		if err := json.Unmarshal(profile.RawOutbound, &got); err != nil {
			t.Fatalf("unmarshal %s RawOutbound: %v", tc.name, err)
		}
		if got.FinalMask != tc.wantMask || got.FinalMaskParam != tc.wantParam {
			t.Fatalf("%s finalmask = %q/%q, want %q/%q", tc.name, got.FinalMask, got.FinalMaskParam, tc.wantMask, tc.wantParam)
		}
	}
}
