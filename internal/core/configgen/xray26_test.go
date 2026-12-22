package configgen

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/xtls/xray-core/core"
)

func testWGKey(b byte) string {
	key := bytes.Repeat([]byte{b}, 32)
	return base64.StdEncoding.EncodeToString(key)
}

func testWarpKeys(t *testing.T) (privPEM, pubPEM string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	privBlock := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER})
	pubBlock := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})
	return string(privBlock), string(pubBlock)
}

func testMLDSA65Verify() string {
	buf := bytes.Repeat([]byte{0x42}, 1952)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func TestXray26ProtocolsLoad(t *testing.T) {
	warpPriv, warpPub := testWarpKeys(t)
	cases := map[string]Outbound{
		"masque-plain": {
			Name:     "masque-1",
			Protocol: "masque",
			Address:  "masque.example.com",
			Port:     443,
			Host:     "masque.example.com",
			Path:     "/.well-known/masque/ip/{target}/{ipproto}/",
			Headers: map[string]string{
				"Host":             "should-be-stripped.example.com",
				"Capsule-Protocol": "?1",
				"X-Custom":         "ok",
			},
		},
		"masque-basic-auth": {
			Name:     "masque-auth",
			Protocol: "masque",
			Address:  "masque.example.com",
			Port:     443,
			Username: "alice",
			Secret:   "s3cr3t",
			Host:     "masque.example.com",
			Path:     "/masque",
			Headers: map[string]string{
				"Host":             "strip.me",
				"Capsule-Protocol": "?1",
				"Authorization":    "Basic should-be-stripped",
				"X-Trace":          "123",
			},
		},
		"masque-warp": {
			Name:          "masque-warp",
			Protocol:      "masque",
			Address:       "engage.cloudflareclient.com",
			Port:          443,
			Secret:        warpPriv,
			PeerPublicKey: warpPub,
			LocalAddress:  []string{"172.16.0.2/32", "2606:4700:110:8a36:df92:102a:9602:fa18/128"},
		},
		"wireguard": {
			Name:          "wg-1",
			Protocol:      "wireguard",
			Address:       "wg.example.com",
			Port:          51820,
			Secret:        testWGKey(0x33),
			PeerPublicKey: testWGKey(0x44),
			PreSharedKey:  testWGKey(0x55),
			LocalAddress:  []string{"10.0.0.2/32"},
			MTU:           1420,
			Reserved:      []byte{1, 2, 3},
		},
		"socks-anon": {
			Name:     "socks-1",
			Protocol: "socks",
			Address:  "127.0.0.1",
			Port:     1080,
		},
		"socks-auth": {
			Name:     "socks-2",
			Protocol: "socks",
			Address:  "127.0.0.1",
			Port:     1081,
			Username: "bob",
			Secret:   "pass123",
		},
		"http-auth-headers": {
			Name:     "http-1",
			Protocol: "http",
			Address:  "proxy.example.com",
			Port:     8080,
			Username: "carol",
			Secret:   "http-pass",
			Headers: map[string]string{
				"X-Proxy-Client": "vRay",
			},
		},
	}

	for name, node := range cases {
		t.Run(name, func(t *testing.T) {
			in := systemProxyInput()
			in.Active = node
			raw, diags, err := Build(in)
			if err != nil {
				t.Fatalf("Build(%s): %v (diags: %+v)", name, err, diags)
			}
			if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
				t.Fatalf("core.LoadConfig(%s): %v\n%s", name, err, raw)
			}

			var cfg map[string]any
			if err := json.Unmarshal(raw, &cfg); err != nil {
				t.Fatal(err)
			}
			outs := cfg["outbounds"].([]any)
			first := outs[0].(map[string]any)
			switch name {
			case "masque-basic-auth":
				ss := first["streamSettings"].(map[string]any)
				ms := ss["masqueSettings"].(map[string]any)
				if ms["user"] != "alice" || ms["pass"] != "s3cr3t" {
					t.Fatalf("expected masque user/pass, got %+v", ms)
				}
				hdrs := ms["headers"].(map[string]any)
				if _, ok := hdrs["Host"]; ok {
					t.Fatal("Host header should be stripped")
				}
				if _, ok := hdrs["Capsule-Protocol"]; ok {
					t.Fatal("Capsule-Protocol header should be stripped")
				}
				if _, ok := hdrs["Authorization"]; ok {
					t.Fatal("Authorization header should be stripped when user/pass present")
				}
				if hdrs["X-Trace"] != "123" {
					t.Fatalf("expected X-Trace=123, got %+v", hdrs)
				}
			case "masque-warp":
				ss := first["streamSettings"].(map[string]any)
				ms := ss["masqueSettings"].(map[string]any)
				if _, ok := ms["user"]; ok {
					t.Fatal("warp mode must not set user")
				}
				if _, ok := ms["pass"]; ok {
					t.Fatal("warp mode must not set pass")
				}
				if _, ok := ms["warp"]; !ok {
					t.Fatal("warp mode must set warp block")
				}
			case "socks-anon", "socks-auth":
				st := first["settings"].(map[string]any)
				if _, ok := st["servers"]; ok {
					t.Fatal("socks must use flat format, not servers array")
				}
			}
		})
	}
}

func TestWireGuardValidation(t *testing.T) {
	t.Run("missing-secret", func(t *testing.T) {
		in := systemProxyInput()
		in.Active = Outbound{
			Name:          "wg",
			Protocol:      "wireguard",
			Address:       "wg.example.com",
			Port:          51820,
			PeerPublicKey: testWGKey(0x44),
		}
		_, diags, err := Build(in)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid, got %v", err)
		}
		if !hasDiagField(diags, "secret") {
			t.Fatalf("expected secret diagnostic, got %+v", diags)
		}
	})
	t.Run("missing-peer-public-key", func(t *testing.T) {
		in := systemProxyInput()
		in.Active = Outbound{
			Name:     "wg",
			Protocol: "wireguard",
			Address:  "wg.example.com",
			Port:     51820,
			Secret:   testWGKey(0x33),
		}
		_, diags, err := Build(in)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid, got %v", err)
		}
		if !hasDiagField(diags, "peerPublicKey") {
			t.Fatalf("expected peerPublicKey diagnostic, got %+v", diags)
		}
	})
	t.Run("bad-reserved-length", func(t *testing.T) {
		in := systemProxyInput()
		in.Active = Outbound{
			Name:          "wg",
			Protocol:      "wireguard",
			Address:       "wg.example.com",
			Port:          51820,
			Secret:        testWGKey(0x33),
			PeerPublicKey: testWGKey(0x44),
			Reserved:      []byte{1, 2},
		}
		_, diags, err := Build(in)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid, got %v", err)
		}
		if !hasDiagField(diags, "reserved") {
			t.Fatalf("expected reserved diagnostic, got %+v", diags)
		}
	})
}

func hasDiagField(diags []Diagnostic, field string) bool {
	for _, d := range diags {
		if d.Field == field {
			return true
		}
	}
	return false
}

func TestSecurityTransportAndHeadersLoad(t *testing.T) {
	t.Run("default-fingerprint-headers-and-ech", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.DefaultFingerprint = "firefox"
		in.Settings.TransportHeaders = map[string]string{
			"Host":       "global-host.example.com",
			"User-Agent": "global-ua",
			"X-Global":   "1",
		}
		in.Active = Outbound{
			Name:          "vless-ws",
			Protocol:      "vless",
			Address:       "ws.example.com",
			Port:          443,
			Secret:        "11111111-2222-3333-4444-555555555555",
			Network:       "ws",
			Path:          "/ws",
			Host:          "cdn.example.com",
			Security:      "tls",
			ECHConfigList: "test.example.com",
			Headers: map[string]string{
				"Host":       "node-host.example.com",
				"User-Agent": "node-ua",
			},
		}
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if strings.Contains(string(raw), `"allowInsecure": true`) {
			t.Fatal("must never emit allowInsecure: true")
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if !strings.Contains(string(raw), `"fingerprint": "firefox"`) {
			t.Fatalf("expected DefaultFingerprint=firefox in config:\n%s", raw)
		}
		if !strings.Contains(string(raw), `"User-Agent": "node-ua"`) || !strings.Contains(string(raw), `"X-Global": "1"`) {
			t.Fatalf("expected merged transport headers:\n%s", raw)
		}
	})

	t.Run("reality-mldsa65", func(t *testing.T) {
		in := systemProxyInput()
		node := realityNode()
		node.Mldsa65Verify = testMLDSA65Verify()
		in.Active = node
		everyBuildLoads(t, in)
	})
}

func TestMuxFallbackAndSkipRules(t *testing.T) {
	t.Run("default-mux-applies-to-vmess", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.DefaultMux = &Mux{Enabled: true, Concurrency: 8, XUDP: 16, UDP443: "reject"}
		in.Active = Outbound{
			Name:     "vmess-1",
			Protocol: "vmess",
			Address:  "vmess.example.com",
			Port:     443,
			Secret:   "11111111-2222-3333-4444-555555555555",
			Network:  "ws",
			Security: "tls",
		}
		raw, _, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if !strings.Contains(string(raw), `"multiplex"`) {
			t.Fatalf("expected multiplex in vmess outbound:\n%s", raw)
		}
	})

	t.Run("skip-mux-on-vision-and-xhttp", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			node Outbound
		}{
			{
				name: "vision",
				node: realityNode(),
			},
			{
				name: "xhttp",
				node: Outbound{
					Name:     "vless-xhttp",
					Protocol: "vless",
					Address:  "xhttp.example.com",
					Port:     443,
					Secret:   "11111111-2222-3333-4444-555555555555",
					Network:  "xhttp",
					Security: "tls",
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				in := systemProxyInput()
				in.Settings.DefaultMux = &Mux{Enabled: true, Concurrency: 8}
				in.Active = tc.node
				raw, _, err := Build(in)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
					t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
				}
				if strings.Contains(string(raw), `"multiplex"`) {
					t.Fatalf("expected multiplex skipped for %s:\n%s", tc.name, raw)
				}
			})
		}
	})
}

func TestFinalMaskVariantsLoad(t *testing.T) {
	t.Run("tcp-fragment", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.TLSFragment = true
		in.Settings.FragMode = "tlshello"
		in.Settings.FragLen = "10-30"
		in.Settings.FragInterval = "10-20"
		in.Active = Outbound{
			Name:     "vless-tls",
			Protocol: "vless",
			Address:  "tls.example.com",
			Port:     443,
			Secret:   "11111111-2222-3333-4444-555555555555",
			Network:  "ws",
			Security: "tls",
		}
		everyBuildLoads(t, in)
	})

	udpCases := []struct {
		name      string
		mask      string
		param     string
		noiseType string
	}{
		{"noise-rand", "noise", "16-64", "rand"},
		{"noise-str", "noise", "hello-noise", "str"},
		{"noise-base64", "noise", base64.StdEncoding.EncodeToString([]byte("noise-bytes")), "base64"},
		{"udphop-floor", "udphop", "2", ""},
		{"udphop-range", "udphop", "10-30", ""},
		{"salamander", "salamander", "salamander-pass", ""},
		{"sudoku", "sudoku", "sudoku-pass", ""},
		{"header-wechat", "header-wechat", "", ""},
		{"header-dtls", "header-dtls", "", ""},
		{"header-srtp", "header-srtp", "", ""},
		{"header-utp", "header-utp", "", ""},
		{"header-dns", "header-dns", "example.com", ""},
	}

	for _, tc := range udpCases {
		t.Run(tc.name, func(t *testing.T) {
			in := systemProxyInput()
			in.Settings.NoiseType = tc.noiseType
			in.Active = Outbound{
				Name:           "hy2",
				Protocol:       "hysteria2",
				Address:        "hy2.example.com",
				Port:           443,
				Secret:         "hy2-pass",
				FinalMask:      tc.mask,
				FinalMaskParam: tc.param,
			}
			raw, diags, err := Build(in)
			if err != nil {
				t.Fatalf("Build(%s): %v (diags: %+v)", tc.name, err, diags)
			}
			if tc.name == "udphop-floor" && !strings.Contains(string(raw), `"interval": "5"`) {
				t.Fatalf("expected udphop interval floored to 5:\n%s", raw)
			}
			if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
				t.Fatalf("core.LoadConfig(%s): %v\n%s", tc.name, err, raw)
			}
		})
	}
}

func TestSockoptAndDialerProxy(t *testing.T) {
	t.Run("sockopt-and-dialer-proxy-loads", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.TCPFastOpen = true
		in.Settings.TCPMPTCP = true
		in.Settings.HappyEyeballs = true
		in.PolicyNodes = []PolicyNode{
			{
				ID: "hop1",
				Outbound: Outbound{
					Name:     "hop-1",
					Protocol: "socks",
					Address:  "127.0.0.1",
					Port:     1080,
				},
			},
		}
		in.Active.DialerProxy = "node:hop1"
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if !strings.Contains(string(raw), `"dialerProxy": "policy-node:hop1"`) {
			t.Fatalf("expected dialerProxy rewritten to policy-node:hop1:\n%s", raw)
		}
	})

	t.Run("dialer-proxy-cycle-rejected", func(t *testing.T) {
		in := systemProxyInput()
		in.PolicyNodes = []PolicyNode{
			{
				ID: "a",
				Outbound: Outbound{
					Name:        "a",
					Protocol:    "socks",
					Address:     "127.0.0.1",
					Port:        1080,
					DialerProxy: "b",
				},
			},
			{
				ID: "b",
				Outbound: Outbound{
					Name:        "b",
					Protocol:    "socks",
					Address:     "127.0.0.1",
					Port:        1081,
					DialerProxy: "policy-node:a",
				},
			},
		}
		in.Active.DialerProxy = "a"
		_, diags, err := Build(in)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for dialerProxy cycle, got %v", err)
		}
		if !hasDiagField(diags, "dialerProxy") {
			t.Fatalf("expected dialerProxy diagnostic, got %+v", diags)
		}
	})

	t.Run("active-to-policy-node-to-active-cycle-rejected", func(t *testing.T) {
		in := systemProxyInput()
		in.PolicyNodes = []PolicyNode{
			{
				ID: "a",
				Outbound: Outbound{
					Name:        "a",
					Protocol:    "socks",
					Address:     "127.0.0.1",
					Port:        1080,
					DialerProxy: TagProxy,
				},
			},
		}
		in.Active.DialerProxy = "policy-node:a"
		_, diags, err := Build(in)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for Active -> PolicyNode -> Active cycle, got %v", err)
		}
		if !hasDiagField(diags, "dialerProxy") {
			t.Fatalf("expected dialerProxy diagnostic, got %+v", diags)
		}
	})

	t.Run("others-self-cycle-and-via-policy-node-rejected", func(t *testing.T) {
		inSelf := systemProxyInput()
		inSelf.Others = []Outbound{
			{
				Name:        "other-0",
				Protocol:    "socks",
				Address:     "127.0.0.1",
				Port:        1080,
				DialerProxy: "node:0",
			},
		}
		_, diags, err := Build(inSelf)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for Others self-cycle, got %v", err)
		}
		if !hasDiagField(diags, "dialerProxy") {
			t.Fatalf("expected dialerProxy diagnostic, got %+v", diags)
		}

		inChain := systemProxyInput()
		inChain.PolicyNodes = []PolicyNode{
			{
				ID: "a",
				Outbound: Outbound{
					Name:        "a",
					Protocol:    "socks",
					Address:     "127.0.0.1",
					Port:        1081,
					DialerProxy: "node:0",
				},
			},
		}
		inChain.Others = []Outbound{
			{
				Name:        "other-0",
				Protocol:    "socks",
				Address:     "127.0.0.1",
				Port:        1080,
				DialerProxy: "policy-node:a",
			},
		}
		_, diags, err = Build(inChain)
		if err != ErrInvalid {
			t.Fatalf("expected ErrInvalid for Others -> PolicyNode -> Others cycle, got %v", err)
		}
		if !hasDiagField(diags, "dialerProxy") {
			t.Fatalf("expected dialerProxy diagnostic, got %+v", diags)
		}
	})

	t.Run("top-level-dialer-proxy-with-fallback-pinned-policy-no-panic", func(t *testing.T) {
		in := systemProxyInput()
		in.PolicyNodes = []PolicyNode{
			{
				ID: "hop1",
				Outbound: Outbound{
					Name:     "hop-1",
					Protocol: "socks",
					Address:  "127.0.0.1",
					Port:     1080,
				},
			},
		}
		in.PolicyGroups = []PolicyGroup{
			{
				ID:      "fb",
				Name:    "fallback-group",
				Type:    "fallback",
				Members: []string{"hop1"},
				Pinned:  "hop1",
			},
		}
		in.Active.DialerProxy = "hop1"
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
	})
}

func TestInboundsRoutingDNSAndLeastLoad(t *testing.T) {
	t.Run("mixed-lan-auth-and-sniffing", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.AllowLAN = true
		in.Settings.LANAuth = true
		in.Settings.LANUser = "lanuser"
		in.Settings.LANPass = "lanpass"
		in.Settings.FakeDNS = true
		in.Settings.SniffRouteOnly = true
		in.Settings.SniffExcluded = []string{"push.apple.com"}
		in.Settings.DomainStrategy = "IPIfNonMatch"
		in.Settings.BlockQUIC = true
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if !strings.Contains(string(raw), `"listen": "0.0.0.0"`) || !strings.Contains(string(raw), `"auth": "password"`) {
			t.Fatalf("expected LAN auth mixed inbound:\n%s", raw)
		}
		if !strings.Contains(string(raw), `"ruleTag": "block-quic"`) {
			t.Fatalf("expected block-quic rule:\n%s", raw)
		}
	})

	t.Run("tun-wfp-dns-and-off-flags", func(t *testing.T) {
		in := tunInput()
		in.Settings.TunRoutingTable = []string{"off"}
		in.Settings.TunOutboundInterface = "off"
		in.Settings.TunAutoDNSToGateway = true
		in.Settings.TunWFPBlockLeak = []string{"dns"}
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if strings.Contains(string(raw), `"autoOutboundsInterface"`) {
			t.Fatalf("expected autoOutboundsInterface omitted when off:\n%s", raw)
		}
		if !strings.Contains(string(raw), `"autoSystemWfpBlockLeak"`) || !strings.Contains(string(raw), `"dns"`) {
			t.Fatalf("expected WFP block leak and fallback dns:\n%s", raw)
		}
	})

	t.Run("dns-advanced-and-domestic", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.DNSQueryStrategy = "UseIPv4"
		in.Settings.DNSEnableParallelQuery = true
		in.Settings.DNSServeStale = true
		in.Settings.DNSHosts = map[string]string{"local.test": "127.0.0.1"}
		in.Settings.DomesticDNS = "223.5.5.5"
		in.Settings.DNSExpectCNIPs = true
		in.Settings.GeoReady = false
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if strings.Contains(string(raw), "geosite:cn") || strings.Contains(string(raw), "geoip:cn") {
			t.Fatalf("must not emit geo tags when GeoReady=false:\n%s", raw)
		}

		in.Settings.GeoReady = true
		rawGeo, _, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(rawGeo), `"geosite:cn"`) || !strings.Contains(string(rawGeo), `"geoip:cn"`) {
			t.Fatalf("expected geosite:cn and geoip:cn when GeoReady=true:\n%s", rawGeo)
		}
		if !strings.Contains(string(rawGeo), `"expectedIPs"`) {
			t.Fatalf("expected canonical expectedIPs field:\n%s", rawGeo)
		}
	})

	t.Run("least-load-policy-group", func(t *testing.T) {
		in := systemProxyInput()
		in.ActivePolicy = "g-load"
		in.PolicyNodes = []PolicyNode{
			{ID: "n1", Outbound: realityNode()},
			{ID: "n2", Outbound: realityNode()},
		}
		in.PolicyGroups = []PolicyGroup{
			{ID: "g-load", Name: "Load", Type: "least-load", Members: []string{"n1", "n2"}},
		}
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		if !strings.Contains(string(raw), `"type": "leastLoad"`) {
			t.Fatalf("expected leastLoad strategy:\n%s", raw)
		}
		if !strings.Contains(string(raw), `"burstObservatory"`) || strings.Contains(string(raw), `"observatory"`) {
			t.Fatalf("expected burstObservatory (without observatory) for leastLoad:\n%s", raw)
		}
		obsSec, err := ExtractSectionJSON(raw, "observatory")
		if err != nil || !strings.Contains(string(obsSec), `"burstObservatory"`) {
			t.Fatalf("ExtractSectionJSON(observatory) should return burstObservatory, got %q err=%v", obsSec, err)
		}
	})
}

func TestOfficialXrayGuideOptimizations(t *testing.T) {
	t.Run("ech-global-doh-normalization-and-ip-guard", func(t *testing.T) {
		in := systemProxyInput()
		in.Settings.DefaultECHConfigList = "doh://1.1.1.1/dns-query"
		in.Active = Outbound{
			Name:                 "vless-ws",
			Protocol:             "vless",
			Address:              "edge.example.com",
			Port:                 443,
			Secret:               "11111111-2222-3333-4444-555555555555",
			Network:              "ws",
			Security:             "tls",
			ALPN:                 "h3,http/1.1",
			VerifyPeerCertByName: "cert.example.com",
		}
		raw, diags, err := Build(in)
		if err != nil {
			t.Fatalf("Build: %v (diags: %+v)", err, diags)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig: %v\n%s", err, raw)
		}
		s := string(raw)
		if !strings.Contains(s, `"echConfigList": "https://1.1.1.1/dns-query"`) {
			t.Fatalf("expected doh:// normalized to https:// in echConfigList:\n%s", s)
		}
		if !strings.Contains(s, `"verifyPeerCertByName": "cert.example.com"`) {
			t.Fatalf("expected verifyPeerCertByName:\n%s", s)
		}
		if strings.Contains(s, `"h3"`) {
			t.Fatalf("expected h3 stripped from ws ALPN:\n%s", s)
		}

		// 纯 IP 节点不携带 SNI/Host 且全局 ECH 未指定 domain+ 时，自动跳过全局 ECH。
		inIP := systemProxyInput()
		inIP.Settings.DefaultECHConfigList = "https://1.1.1.1/dns-query"
		inIP.Active = Outbound{
			Name:     "vless-ip",
			Protocol: "vless",
			Address:  "1.2.3.4",
			Port:     443,
			Secret:   "11111111-2222-3333-4444-555555555555",
			Network:  "ws",
			Security: "tls",
		}
		rawIP, _, err := Build(inIP)
		if err != nil {
			t.Fatalf("Build IP node: %v", err)
		}
		if strings.Contains(string(rawIP), `"echConfigList"`) {
			t.Fatalf("expected global ECH skipped for IP-only node:\n%s", rawIP)
		}
	})

	t.Run("grpc-skips-mux-and-xhttp-uses-xhttp-headers", func(t *testing.T) {
		inGRPC := systemProxyInput()
		inGRPC.Settings.DefaultMux = &Mux{Enabled: true, Concurrency: 8}
		inGRPC.Active = Outbound{
			Name:     "vless-grpc",
			Protocol: "vless",
			Address:  "grpc.example.com",
			Port:     443,
			Secret:   "11111111-2222-3333-4444-555555555555",
			Network:  "grpc",
			Service:  "tun",
			Security: "tls",
		}
		rawGRPC, _, err := Build(inGRPC)
		if err != nil {
			t.Fatalf("Build grpc: %v", err)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(rawGRPC)); err != nil {
			t.Fatalf("core.LoadConfig grpc: %v\n%s", err, rawGRPC)
		}
		if strings.Contains(string(rawGRPC), `"multiplex"`) {
			t.Fatalf("expected multiplex skipped on grpc:\n%s", rawGRPC)
		}

		inXHTTP := systemProxyInput()
		inXHTTP.Settings.TransportHeaders = map[string]string{"Sec-Fetch-Mode": "websocket"}
		inXHTTP.Settings.XHTTPHeaders = map[string]string{"Sec-Fetch-Mode": "cors"}
		inXHTTP.Active = Outbound{
			Name:     "vless-xhttp",
			Protocol: "vless",
			Address:  "xhttp.example.com",
			Port:     443,
			Secret:   "11111111-2222-3333-4444-555555555555",
			Network:  "xhttp",
			Security: "tls",
		}
		rawXHTTP, _, err := Build(inXHTTP)
		if err != nil {
			t.Fatalf("Build xhttp: %v", err)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(rawXHTTP)); err != nil {
			t.Fatalf("core.LoadConfig xhttp: %v\n%s", err, rawXHTTP)
		}
		if !strings.Contains(string(rawXHTTP), `"Sec-Fetch-Mode": "cors"`) {
			t.Fatalf("expected XHTTPHeaders used for xhttp:\n%s", rawXHTTP)
		}
	})

	t.Run("reality-shortid-and-unsafe-fingerprint-guards", func(t *testing.T) {
		inBadSID := systemProxyInput()
		node := realityNode()
		node.ShortID = "xyz"
		inBadSID.Active = node
		_, diags, err := Build(inBadSID)
		if err != ErrInvalid || !hasDiagField(diags, "shortId") {
			t.Fatalf("expected ErrInvalid with shortId diagnostic, got err=%v diags=%+v", err, diags)
		}

		inUnsafeFP := systemProxyInput()
		node2 := realityNode()
		node2.Fingerprint = "unsafe"
		inUnsafeFP.Active = node2
		raw, _, err := Build(inUnsafeFP)
		if err != nil {
			t.Fatalf("Build reality with unsafe fp: %v", err)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig reality: %v\n%s", err, raw)
		}
		if !strings.Contains(string(raw), `"fingerprint": "chrome"`) {
			t.Fatalf("expected reality unsafe fingerprint normalized to chrome:\n%s", raw)
		}
	})

	t.Run("node-dialer-inherits-stealth-settings", func(t *testing.T) {
		node := Outbound{
			Name:     "vless-ws",
			Protocol: "vless",
			Address:  "ws.example.com",
			Port:     443,
			Secret:   "11111111-2222-3333-4444-555555555555",
			Network:  "ws",
			Security: "tls",
		}
		raw, err := BuildNodeDialerWithSettings(node, Settings{
			DefaultFingerprint:   "safari",
			DefaultECHConfigList: "https://1.1.1.1/dns-query",
			TransportHeaders:     map[string]string{"User-Agent": "TestBrowser/1.0"},
		})
		if err != nil {
			t.Fatalf("BuildNodeDialerWithSettings: %v", err)
		}
		if _, err := core.LoadConfig("json", bytes.NewReader(raw)); err != nil {
			t.Fatalf("core.LoadConfig node dialer: %v\n%s", err, raw)
		}
		s := string(raw)
		if !strings.Contains(s, `"fingerprint":"safari"`) || !strings.Contains(s, `"User-Agent":"TestBrowser/1.0"`) || !strings.Contains(s, `"echConfigList":"https://1.1.1.1/dns-query"`) {
			t.Fatalf("expected stealth settings in node dialer config: %s", s)
		}
	})
}

func TestRedactAndExtractSectionJSON(t *testing.T) {
	in := systemProxyInput()
	in.Settings.AllowLAN = true
	in.Settings.LANAuth = true
	in.Settings.LANUser = "admin"
	in.Settings.LANPass = "super-secret-lan"
	in.Active = realityNode()
	in.Active.Mldsa65Verify = testMLDSA65Verify()

	raw, _, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}

	redacted, err := RedactJSON(raw)
	if err != nil {
		t.Fatalf("RedactJSON: %v", err)
	}
	redactedStr := string(redacted)
	for _, secret := range []string{
		"11111111-2222-3333-4444-555555555555",
		"qHVQgljCf-qjNBmOC9HBPAjhHEHDjqOtptIN7qCWWUc",
		"super-secret-lan",
		in.Active.Mldsa65Verify,
	} {
		if strings.Contains(redactedStr, secret) {
			t.Fatalf("secret %q leaked in RedactJSON output", secret)
		}
	}
	for _, marker := range []string{
		`<REDACTED:UUID>`,
		`<REDACTED:REALITY_PBK>`,
		`<REDACTED:REALITY_SID>`,
		`<REDACTED:MLDSA65>`,
		`<REDACTED:LAN_AUTH>`,
	} {
		if !strings.Contains(redactedStr, marker) {
			t.Fatalf("expected marker %q in RedactJSON output:\n%s", marker, redactedStr)
		}
	}

	dnsSec, err := ExtractSectionJSON(redacted, "dns")
	if err != nil {
		t.Fatalf("ExtractSectionJSON(dns): %v", err)
	}
	if !strings.Contains(string(dnsSec), `"dns"`) || strings.Contains(string(dnsSec), `"inbounds"`) {
		t.Fatalf("unexpected dns section:\n%s", dnsSec)
	}

	allSec, err := ExtractSectionJSON(redacted, "all")
	if err != nil {
		t.Fatalf("ExtractSectionJSON(all): %v", err)
	}
	if string(allSec) != string(redacted) {
		t.Fatal("ExtractSectionJSON(all) should return full JSON")
	}

	missingSec, err := ExtractSectionJSON(redacted, "nonexistent")
	if err != nil {
		t.Fatalf("ExtractSectionJSON(nonexistent): %v", err)
	}
	if string(missingSec) != "null" {
		t.Fatalf("expected null for missing section, got %q", string(missingSec))
	}

	// VLESS 后量子 encryption 应脱敏，常规 "none" 保持明文。
	if !strings.Contains(redactedStr, `"encryption": "none"`) {
		t.Fatalf("expected encryption none kept unredacted:\n%s", redactedStr)
	}
	inPQ := systemProxyInput()
	inPQ.Active = realityNode()
	inPQ.Active.Encryption = "mlkem768x25519plus.native.0rtt.SECRETKEYMATERIAL"
	rawPQ, _, err := Build(inPQ)
	if err != nil {
		t.Fatalf("Build PQ: %v", err)
	}
	redPQ, err := RedactJSON(rawPQ)
	if err != nil {
		t.Fatalf("RedactJSON PQ: %v", err)
	}
	if strings.Contains(string(redPQ), "SECRETKEYMATERIAL") || !strings.Contains(string(redPQ), "<REDACTED:VLESS_ENC>") {
		t.Fatalf("expected VLESS PQ encryption redacted:\n%s", redPQ)
	}
}
