package suburl

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

// parseLinkForTest 把解析诊断转换成 error，便于测试直接断言。
func parseLinkForTest(raw string) (store.Profile, error) {
	p, diag := parseLink(strings.TrimSpace(raw))
	if diag != nil {
		return store.Profile{}, fmt.Errorf("%s: %s", diag.Field, diag.Message)
	}
	return p, nil
}

// 每种解析器都必须保留链接描述的传输层和安全配置。
//
// 否则导入时只会保留名称、地址、端口和密钥：基于 WebSocket 的 REALITY
// 节点会悄悄变成普通 TCP，连接失败时看起来像服务器故障。生成器只能根据
// 出站 JSON 中记录的内容构建配置，因此链接中的细节必须在导入后保留。
func TestImportKeepsTransportAndSecurity(t *testing.T) {
	cases := []struct {
		name string
		link string
		want configgen.Outbound
	}{
		{
			name: "vless reality ws",
			link: "vless://11111111-2222-3333-4444-555555555555@jp.example.com:443" +
				"?type=ws&path=%2Fws&host=cdn.example.com&security=reality" +
				"&pbk=PUBKEY&sid=abcd&sni=www.microsoft.com&fp=chrome&flow=xtls-rprx-vision#A",
			want: configgen.Outbound{
				Name: "A", Protocol: "vless", Address: "jp.example.com", Port: 443,
				Secret:  "11111111-2222-3333-4444-555555555555",
				Network: "ws", Path: "/ws", Host: "cdn.example.com",
				Security: "reality", SNI: "www.microsoft.com", Fingerprint: "chrome",
				PublicKey: "PUBKEY", ShortID: "abcd", Flow: "xtls-rprx-vision",
			},
		},
		{
			name: "trojan tls grpc",
			link: "trojan://pass@tr.example.com:8443" +
				"?type=grpc&serviceName=mygrpc&security=tls&sni=tr.example.com&fp=firefox#B",
			want: configgen.Outbound{
				Name: "B", Protocol: "trojan", Address: "tr.example.com", Port: 8443,
				Secret: "pass", Network: "grpc", Service: "mygrpc",
				Security: "tls", SNI: "tr.example.com", Fingerprint: "firefox",
			},
		},
		{
			name: "hysteria2 tls",
			link: "hy2://auth@hy.example.com:443?security=tls&sni=hy.example.com&insecure=0#C",
			want: configgen.Outbound{
				Name: "C", Protocol: "hysteria2", Address: "hy.example.com", Port: 443,
				Secret: "auth", Security: "tls", SNI: "hy.example.com",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseLinkForTest(tc.link)
			if err != nil {
				t.Fatalf("ParseLink: %v", err)
			}
			if len(p.RawOutbound) == 0 {
				t.Fatal("RawOutbound is empty: the transport is lost on import")
			}
			var got configgen.Outbound
			if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
				t.Fatalf("RawOutbound is not an outbound: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("outbound = %+v\nwant        %+v", got, tc.want)
			}
		})
	}
}

// vmess 链接通过 JSON 字段而不是查询字符串携带传输配置。
func TestImportVMessKeepsTransport(t *testing.T) {
	body := `{"ps":"D","add":"vm.example.com","port":"443","id":"11111111-2222-3333-4444-555555555555",` +
		`"net":"ws","path":"/vm","host":"cdn.example.com","tls":"tls","sni":"vm.example.com",` +
		`"alpn":["h2","http/1.1"],"fp":"chrome","scy":"auto"}`
	link := "vmess://" + base64.StdEncoding.EncodeToString([]byte(body))

	p, err := parseLinkForTest(link)
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	if len(p.RawOutbound) == 0 {
		t.Fatal("RawOutbound is empty: the vmess transport is lost on import")
	}
	var got configgen.Outbound
	if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
		t.Fatalf("RawOutbound is not an outbound: %v", err)
	}
	want := configgen.Outbound{
		Name: "D", Protocol: "vmess", Address: "vm.example.com", Port: 443,
		Secret:  "11111111-2222-3333-4444-555555555555",
		Network: "ws", Path: "/vm", Host: "cdn.example.com",
		Security: "tls", SNI: "vm.example.com", Fingerprint: "chrome",
		ALPN: "h2,http/1.1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("outbound = %+v\nwant        %+v", got, want)
	}
}

// 普通链接仍会生成出站配置，使生成器只需处理一种结构。
func TestImportPlainLinkStillHasOutbound(t *testing.T) {
	for _, link := range []string{
		"vless://uuid@plain.example.com:80?security=none#P",
		"trojan://pass@plain.example.com:80#P",
		"hy2://auth@plain.example.com:80#P",
	} {
		p, err := parseLinkForTest(link)
		if err != nil {
			t.Fatalf("ParseLink(%q): %v", link, err)
		}
		var got configgen.Outbound
		if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
			t.Fatalf("ParseLink(%q) RawOutbound: %v", link, err)
		}
		if got.Security != "" || got.Network != "" {
			t.Fatalf("ParseLink(%q) invented transport/security: %+v", link, got)
		}
	}
}

// 带 Vision 的 REALITY VLESS 链接可解析，并保留名称和 uuid。
func TestParseVLESSReality(t *testing.T) {
	link := "vless://11111111-2222-3333-4444-555555555555@jp.example.com:443" +
		"?type=tcp&security=reality&pbk=PUBKEY&sid=abcd&sni=www.microsoft.com" +
		"&fp=chrome&flow=xtls-rprx-vision#%E4%B8%9C%E4%BA%AC"

	p, err := parseLinkForTest(link)
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	if p.Protocol != store.ProtoVLESS {
		t.Fatalf("protocol = %s", p.Protocol)
	}
	if p.Address != "jp.example.com" || p.Port != 443 {
		t.Fatalf("address = %s:%d", p.Address, p.Port)
	}
	if p.SecretRef != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("uuid = %q", p.SecretRef)
	}
	if p.Name != "东京" {
		t.Fatalf("name = %q, want 东京 (percent-decoded)", p.Name)
	}
}

// 缺少公钥的 REALITY 会被拒绝，并返回字段级诊断。
func TestParseVLESSRealityNeedsPublicKey(t *testing.T) {
	link := "vless://uuid@host.example.com:443?security=reality&sni=a.com"
	_, err := parseLinkForTest(link)
	if err == nil {
		t.Fatal("expected an error for REALITY without pbk")
	}
	if !strings.Contains(err.Error(), "pbk") {
		t.Fatalf("err = %v, want it to name pbk", err)
	}
}

// 缺少地址或端口时，会在对应字段上报告。
func TestParseLinkMissingParts(t *testing.T) {
	cases := map[string]string{
		"vless://uuid@:443":     "address",
		"vless://uuid@host.com": "port",
		"vless://uuid@host:0":   "port",
	}
	for link, field := range cases {
		_, err := parseLinkForTest(link)
		if err == nil {
			t.Fatalf("%s: expected an error", link)
		}
		if !strings.Contains(err.Error(), field) {
			t.Fatalf("%s: err = %v, want it to name %s", link, err, field)
		}
	}
}

// v2rayN 风格的 vmess 链接可从 base64 JSON 解析，端口可为数字或字符串。
func TestParseVMess(t *testing.T) {
	for _, port := range []string{`443`, `"443"`} {
		payload := `{"ps":"tokyo","add":"jp.example.com","port":` + port + `,"id":"uuid-1"}`
		link := "vmess://" + base64.StdEncoding.EncodeToString([]byte(payload))
		p, err := parseLinkForTest(link)
		if err != nil {
			t.Fatalf("port %s: ParseLink: %v", port, err)
		}
		if p.Protocol != store.ProtoVMess || p.Port != 443 || p.Name != "tokyo" {
			t.Fatalf("port %s: got %+v", port, p)
		}
	}
}

// Trojan 会保留密码。
func TestParseTrojan(t *testing.T) {
	p, err := parseLinkForTest("trojan://secret@sg.example.com:8443?sni=sg.example.com#Singapore")
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	if p.Protocol != store.ProtoTrojan || p.SecretRef != "secret" || p.Name != "Singapore" {
		t.Fatalf("got %+v", p)
	}
}

// ss 链接的 SIP002 形式和旧版 base64 形式都能解析。
func TestParseShadowsocksForms(t *testing.T) {
	userinfo := base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:pass"))

	sip002 := "ss://" + userinfo + "@hk.example.com:8388#HK"
	legacy := "ss://" + base64.StdEncoding.EncodeToString([]byte("chacha20-ietf-poly1305:pass@hk.example.com:8388")) + "#HK"
	ipv6 := "ss://" + userinfo + "@[2001:db8::1]:8388#HK6"

	for name, tc := range map[string]struct {
		link string
		host string
	}{
		"sip002": {sip002, "hk.example.com"},
		"legacy": {legacy, "hk.example.com"},
		"ipv6":   {ipv6, "2001:db8::1"},
	} {
		p, err := parseLinkForTest(tc.link)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p.Protocol != store.ProtoShadowsocks || p.Port != 8388 || p.Address != tc.host {
			t.Fatalf("%s: got %+v", name, p)
		}
		if p.SecretRef != "pass" {
			t.Fatalf("%s: secret = %q, want pass", name, p.SecretRef)
		}
		var got configgen.Outbound
		if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
			t.Fatalf("%s: RawOutbound decode: %v", name, err)
		}
		if got.Method != "chacha20-ietf-poly1305" || got.Secret != "pass" {
			t.Fatalf("%s: outbound method/secret = %q/%q", name, got.Method, got.Secret)
		}
	}
}

func TestParseSplitHTTPMapsToXHTTP(t *testing.T) {
	p, err := parseLinkForTest("vless://11111111-2222-3333-4444-555555555555@x.example.com:443?type=splithttp&path=%2Fx&security=tls&sni=x.example.com#X")
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	var got configgen.Outbound
	if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
		t.Fatalf("RawOutbound decode: %v", err)
	}
	if got.Network != "xhttp" || got.Path != "/x" {
		t.Fatalf("got network=%q path=%q", got.Network, got.Path)
	}
}

// Hysteria2 从 URL 的 userinfo 中读取认证信息。
func TestParseHysteria2(t *testing.T) {
	p, err := parseLinkForTest("hysteria2://auth-token@us.example.com:443?sni=us.example.com#US")
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	if p.Protocol != store.ProtoHysteria2 || p.SecretRef != "auth-token" {
		t.Fatalf("got %+v", p)
	}
}

// 标准 Hysteria2 分享链接的 obfs=salamander/obfs-password 会映射到
// FinalMask/FinalMaskParam；显式 vRay finalmask 参数优先，合法无混淆节点保持不变。
func TestParseHysteria2ObfsMapping(t *testing.T) {
	cases := []struct {
		name      string
		link      string
		wantMask  string
		wantParam string
	}{
		{
			name:      "salamander",
			link:      "hy2://auth@hy.example.com:443?sni=hy.example.com&obfs=salamander&obfs-password=obfs-secret#Obfs",
			wantMask:  "salamander",
			wantParam: "obfs-secret",
		},
		{
			name:      "salamander case-insensitive",
			link:      "hysteria2://auth@hy.example.com:443?obfs=Salamander&obfs-password=upper#Obfs",
			wantMask:  "salamander",
			wantParam: "upper",
		},
		{
			name: "explicit finalmask wins",
			link: "hy2://auth@hy.example.com:443?obfs=salamander" +
				"&obfs-password=std&finalmask=noise&finalmaskParam=16-64#Obfs" +
				"&finalmask=noise" +
				"&finalmaskParam=16-64",
			wantMask:  "noise",
			wantParam: "16-64",
		},
		{
			name:      "explicit finalmaskParam wins",
			link:      "hy2://auth@hy.example.com:443?obfs=salamander&obfs-password=std&finalmaskParam=explicit#Param",
			wantMask:  "salamander",
			wantParam: "explicit",
		},
		{
			name:      "explicit salamander inherits missing param",
			link:      "hy2://auth@hy.example.com:443?obfs=salamander&obfs-password=std&finalmask=salamander#ExplicitSalamander",
			wantMask:  "salamander",
			wantParam: "std",
		},
		{
			name:      "explicit finalmask does not inherit standard obfs password",
			link:      "hy2://auth@hy.example.com:443?obfs=salamander&obfs-password=std&finalmask=noise#NoiseOnly",
			wantMask:  "noise",
			wantParam: "",
		},
		{
			name:      "no obfs",
			link:      "hy2://auth@hy.example.com:443?sni=hy.example.com#Plain",
			wantMask:  "",
			wantParam: "",
		},
		{
			name:      "empty obfs",
			link:      "hy2://auth@hy.example.com:443?obfs=&obfs-password=ignored#Empty",
			wantMask:  "",
			wantParam: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseLinkForTest(tc.link)
			if err != nil {
				t.Fatalf("parseLinkForTest: %v", err)
			}
			if p.Protocol != store.ProtoHysteria2 || p.SecretRef != "auth" {
				t.Fatalf("protocol/secret = %s/%q, want hysteria2/auth", p.Protocol, p.SecretRef)
			}
			var got configgen.Outbound
			if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
				t.Fatalf("unmarshal RawOutbound: %v", err)
			}
			if got.FinalMask != tc.wantMask || got.FinalMaskParam != tc.wantParam {
				t.Fatalf("finalmask = %q/%q, want %q/%q", got.FinalMask, got.FinalMaskParam, tc.wantMask, tc.wantParam)
			}
		})
	}
}

// 非空但不支持的 obfs 不能被静默当成无混淆 Hysteria2 导入。
func TestParseHysteria2UnknownObfsProducesDiagnostic(t *testing.T) {
	res := ParseText(strings.Join([]string{
		"hy2://auth@bad.example.com:443?obfs=gecko&obfs-password=x#Bad",
		"hy2://auth@ok.example.com:443#Good",
	}, "\n"))
	if len(res.Profiles) != 1 || res.Profiles[0].Name != "Good" {
		t.Fatalf("profiles = %+v, want only Good", res.Profiles)
	}
	if len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want 1", res.Diagnostics)
	}
	diag := res.Diagnostics[0]
	if diag.Line != 1 || diag.Field != "obfs" || !strings.Contains(diag.Message, "gecko") {
		t.Fatalf("diagnostic = %+v, want line 1 / field obfs / gecko", diag)
	}
}

// Salamander 必须进入生成配置的 UDP stream finalmask，H2 auth 仍留在 hysteriaSettings。
func TestHysteria2ObfsGeneratesUDPFinalMask(t *testing.T) {
	p, err := parseLinkForTest("hy2://auth@hy.example.com:443?sni=hy.example.com&obfs=salamander&obfs-password=obfs-secret#Obfs")
	if err != nil {
		t.Fatalf("parseLinkForTest: %v", err)
	}
	var outbound configgen.Outbound
	if err := json.Unmarshal(p.RawOutbound, &outbound); err != nil {
		t.Fatalf("unmarshal RawOutbound: %v", err)
	}
	raw, diags, err := configgen.Build(configgen.Input{
		Active:   outbound,
		Mode:     configgen.ModeSystemProxy,
		Settings: configgen.Settings{MixedPort: 2080},
	})
	if err != nil {
		t.Fatalf("configgen.Build: %v (diagnostics: %+v)", err, diags)
	}

	var cfg struct {
		Outbounds []struct {
			Tag            string `json:"tag"`
			StreamSettings struct {
				Network          string `json:"network"`
				HysteriaSettings struct {
					Auth string `json:"auth"`
				} `json:"hysteriaSettings"`
				FinalMask *struct {
					UDP []struct {
						Type     string         `json:"type"`
						Settings map[string]any `json:"settings"`
					} `json:"udp"`
				} `json:"finalmask"`
			} `json:"streamSettings"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("unmarshal generated config: %v", err)
	}
	for _, o := range cfg.Outbounds {
		if o.Tag != configgen.TagProxy {
			continue
		}
		if o.StreamSettings.Network != "hysteria" {
			t.Fatalf("stream network = %q, want hysteria", o.StreamSettings.Network)
		}
		if o.StreamSettings.HysteriaSettings.Auth != "auth" {
			t.Fatalf("hysteria auth = %q, want auth", o.StreamSettings.HysteriaSettings.Auth)
		}
		fm := o.StreamSettings.FinalMask
		if fm == nil || len(fm.UDP) != 1 {
			t.Fatalf("finalmask = %+v, want one UDP entry", fm)
		}
		if fm.UDP[0].Type != "salamander" {
			t.Fatalf("finalmask UDP type = %q, want salamander", fm.UDP[0].Type)
		}
		if fm.UDP[0].Settings["password"] != "obfs-secret" {
			t.Fatalf("salamander settings = %+v, want obfs-secret", fm.UDP[0].Settings)
		}
		return
	}
	t.Fatalf("proxy outbound not found in generated config:\n%s", raw)
}

// 不支持的 scheme 会按名称拒绝。
func TestParseUnsupportedScheme(t *testing.T) {
	_, err := parseLinkForTest("ftp://abc@host:1")
	if err == nil || !strings.Contains(err.Error(), "ftp") {
		t.Fatalf("err = %v, want it to name the scheme", err)
	}
}

// 批量解析会保留有效行，并用从 1 开始的编号报告无效行。
func TestParseTextKeepsGoodLinesAndReportsBad(t *testing.T) {
	text := strings.Join([]string{
		"# a comment",
		"vless://uuid@a.example.com:443?security=tls&sni=a.com#A",
		"this line is garbage",
		"",
		"trojan://p@b.example.com:443#B",
		"vless://uuid@c.example.com:443?security=reality", // 缺少 pbk
	}, "\n")

	res := ParseText(text)
	if len(res.Profiles) != 2 {
		t.Fatalf("%d profiles, want 2", len(res.Profiles))
	}
	if len(res.Diagnostics) != 2 {
		t.Fatalf("%d diagnostics, want 2: %+v", len(res.Diagnostics), res.Diagnostics)
	}
	if res.Diagnostics[0].Line != 3 {
		t.Fatalf("first diagnostic line = %d, want 3", res.Diagnostics[0].Line)
	}
	if res.Diagnostics[1].Line != 6 {
		t.Fatalf("second diagnostic line = %d, want 6", res.Diagnostics[1].Line)
	}
	if res.Diagnostics[1].Field != "pbk" {
		t.Fatalf("second diagnostic field = %q, want pbk", res.Diagnostics[1].Field)
	}
}

// base64 订阅正文会展开为其包含的各行。
func TestParseTextDecodesBase64Subscription(t *testing.T) {
	inner := "vless://uuid@a.example.com:443#A\ntrojan://p@b.example.com:443#B"
	body := base64.StdEncoding.EncodeToString([]byte(inner))

	res := ParseText(body)
	if len(res.Profiles) != 2 {
		t.Fatalf("%d profiles, want 2 (diagnostics: %+v)", len(res.Profiles), res.Diagnostics)
	}
	if len(res.Diagnostics) != 0 {
		t.Fatalf("unexpected diagnostics: %+v", res.Diagnostics)
	}
}

// 流量响应头可解析，无效响应头不会返回结果。
func TestParseSubscriptionUserInfo(t *testing.T) {
	info, ok := ParseSubscriptionUserInfo("upload=100; download=200; total=1000; expire=1767225600")
	if !ok {
		t.Fatal("expected the header to parse")
	}
	if info.Upload != 100 || info.Download != 200 || info.Total != 1000 || info.Expire != 1767225600 {
		t.Fatalf("got %+v", info)
	}

	if _, ok := ParseSubscriptionUserInfo(""); ok {
		t.Fatal("empty header should not parse")
	}
	if _, ok := ParseSubscriptionUserInfo("garbage"); ok {
		t.Fatal("junk header should not parse")
	}
}

func TestParseV3ProtocolsAndParams(t *testing.T) {
	b64UserPass := base64.RawURLEncoding.EncodeToString([]byte("alice:secret"))
	cases := []struct {
		name string
		link string
		want configgen.Outbound
	}{
		{
			name: "wireguard",
			link: "wireguard://PRIVKEY@wg.example.com:51820?publickey=PEERPUB&presharedkey=PSKVAL&address=10.0.0.2/32,fd00::2/128&mtu=1280&reserved=1,2,3#WG%20Node",
			want: configgen.Outbound{
				Name:          "WG Node",
				Protocol:      "wireguard",
				Address:       "wg.example.com",
				Port:          51820,
				Secret:        "PRIVKEY",
				PeerPublicKey: "PEERPUB",
				PreSharedKey:  "PSKVAL",
				LocalAddress:  []string{"10.0.0.2/32", "fd00::2/128"},
				MTU:           1280,
				Reserved:      []byte{1, 2, 3},
			},
		},
		{
			name: "wg alias",
			link: "wg://PRIV2@wg2.example.com:51820?pbk=PUB2&psk=PSK2&localAddress=172.16.0.2/32#WG2",
			want: configgen.Outbound{
				Name:          "WG2",
				Protocol:      "wireguard",
				Address:       "wg2.example.com",
				Port:          51820,
				Secret:        "PRIV2",
				PeerPublicKey: "PUB2",
				PreSharedKey:  "PSK2",
				LocalAddress:  []string{"172.16.0.2/32"},
			},
		},
		{
			name: "masque",
			link: "masque://user:pass@mq.example.com:443?host=cdn.example.com&sni=mq.example.com&path=/masque&pbk=MQPUB&address=10.8.0.2/32&mtu=1350#MASQUE",
			want: configgen.Outbound{
				Name:          "MASQUE",
				Protocol:      "masque",
				Address:       "mq.example.com",
				Port:          443,
				Username:      "user",
				Secret:        "pass",
				Host:          "cdn.example.com",
				SNI:           "mq.example.com",
				Path:          "/masque",
				PeerPublicKey: "MQPUB",
				LocalAddress:  []string{"10.8.0.2/32"},
				MTU:           1350,
			},
		},
		{
			name: "socks5 plain",
			link: "socks5://bob:pw123@s5.example.com:1080#S5",
			want: configgen.Outbound{
				Name:     "S5",
				Protocol: "socks",
				Address:  "s5.example.com",
				Port:     1080,
				Username: "bob",
				Secret:   "pw123",
			},
		},
		{
			name: "socks base64 userinfo",
			link: "socks://" + b64UserPass + "@s4.example.com:1081#S4",
			want: configgen.Outbound{
				Name:     "S4",
				Protocol: "socks",
				Address:  "s4.example.com",
				Port:     1081,
				Username: "alice",
				Secret:   "secret",
			},
		},
		{
			name: "http proxy",
			link: "http://u1:p1@http.example.com:8080#HTTP",
			want: configgen.Outbound{
				Name:     "HTTP",
				Protocol: "http",
				Address:  "http.example.com",
				Port:     8080,
				Username: "u1",
				Secret:   "p1",
			},
		},
		{
			name: "https proxy",
			link: "https://u2:p2@https.example.com:8443?sni=https.example.com#HTTPS",
			want: configgen.Outbound{
				Name:     "HTTPS",
				Protocol: "http",
				Address:  "https.example.com",
				Port:     8443,
				Username: "u2",
				Secret:   "p2",
				Security: "tls",
				SNI:      "https.example.com",
			},
		},
		{
			name: "vless v3 anti-censorship params",
			link: "vless://11111111-2222-3333-4444-555555555555@v3.example.com:443?type=httpupgrade&path=/up&host=h.example.com&security=reality&pbk=PUB&pqv=MLDSA65&ech=ECHDATA&pcs=SHA256PIN&finalmask=noise&finalmaskParam=16-64&dialerProxy=relay#V3",
			want: configgen.Outbound{
				Name:                 "V3",
				Protocol:             "vless",
				Address:              "v3.example.com",
				Port:                 443,
				Secret:               "11111111-2222-3333-4444-555555555555",
				Network:              "httpupgrade",
				Path:                 "/up",
				Host:                 "h.example.com",
				Security:             "reality",
				PublicKey:            "PUB",
				Mldsa65Verify:        "MLDSA65",
				ECHConfigList:        "ECHDATA",
				PinnedPeerCertSHA256: "SHA256PIN",
				FinalMask:            "noise",
				FinalMaskParam:       "16-64",
				DialerProxy:          "relay",
			},
		},
		{
			name: "trojan and hy2 alias params",
			link: "trojan://tpw@tr.example.com:443?security=tls&sni=tr.example.com&mldsa65Verify=ML2&echConfigList=ECH2&pinnedPeerCertSha256=PIN2&finalmask=salamander&finalmaskParam=k#TR2",
			want: configgen.Outbound{
				Name:                 "TR2",
				Protocol:             "trojan",
				Address:              "tr.example.com",
				Port:                 443,
				Secret:               "tpw",
				Security:             "tls",
				SNI:                  "tr.example.com",
				Mldsa65Verify:        "ML2",
				ECHConfigList:        "ECH2",
				PinnedPeerCertSHA256: "PIN2",
				FinalMask:            "salamander",
				FinalMaskParam:       "k",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseLinkForTest(tc.link)
			if err != nil {
				t.Fatalf("parseLinkForTest: %v", err)
			}
			var got configgen.Outbound
			if err := json.Unmarshal(p.RawOutbound, &got); err != nil {
				t.Fatalf("unmarshal RawOutbound: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("outbound = %+v\nwant        %+v", got, tc.want)
			}
		})
	}
}
