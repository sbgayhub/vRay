package app

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	xray "github.com/xtls/xray-core/core"

	"github.com/sbgayhub/vray/internal/app/probe"
	"github.com/sbgayhub/vray/internal/core"
	"github.com/sbgayhub/vray/internal/paths"
	"github.com/sbgayhub/vray/internal/store"
)

// 真实核心会接受 hysteria2 节点。
//
// 有用户报告：hysteria2 节点导入正常，但连接时提示“不支持的协议”。生成器只识别 vless/vmess/trojan/shadowsocks，因此协议检查在构建任何配置之前就拒绝了它。本测试用 hysteria2 outbound 启动真实 Xray，这是验证配置结构正确的唯一证据：传输层从 streamSettings 读取认证信息，而密码放错位置的配置仍然能解析。
func TestRealEngineStartsHysteria2Node(t *testing.T) {
	dir := t.TempDir()
	p := paths.Paths{Root: dir}
	if err := p.Prepare(); err != nil {
		t.Fatalf("Prepare: %v", err)
	}

	mixedPort := freePort(t)
	apiPort := freePort(t)

	st := NewState(Snapshot{Phase: PhaseIdle, Mode: "system-proxy", DataRoot: dir})
	storer := store.NewFile(p.DB())
	set := store.DefaultSettings()
	set.MixedPort = mixedPort
	if err := storer.SetSettings(set); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	engine := core.New()
	defer func() { _ = engine.Stop() }()
	svc := New(st, storer, NewMemSecrets(), engine, p)

	raw := json.RawMessage(`{
		"name":"hy","protocol":"hysteria2","address":"127.0.0.1","port":1,
		"secret":"hy2-password","security":"tls","sni":"hy.example.com"
	}`)
	if err := svc.AddTestProfile(store.Profile{
		ID: "hy", Name: "hy", Protocol: store.ProtoHysteria2,
		Address: "127.0.0.1", Port: 1, RawOutbound: raw,
	}, "hy2-password"); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	svc.SetAPIPort(apiPort)

	if err := svc.connectForTest("hy"); err != nil {
		t.Fatalf("the real core rejected the hysteria2 node: %v (problem %+v)",
			err, st.Snapshot().Problem)
	}
	if !engine.Running() {
		t.Fatal("engine not running after a successful connect")
	}
	if !waitListening(t, mixedPort) {
		t.Fatalf("mixed inbound never listened on %d", mixedPort)
	}
}

type localHysteria2Request struct {
	Method    string
	Path      string
	Host      string
	UserAgent string
}

type localHysteria2Server struct {
	port     int
	pin      string
	target   string
	requests chan localHysteria2Request
}

func freeUDPPort(t *testing.T) int {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

func localHysteria2Certificate(t *testing.T) (certPEM, keyPEM, pin string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		t.Fatalf("generate serial: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "hysteria2.test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"hysteria2.test"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	sum := sha256.Sum256(certDER)
	return certPEM, keyPEM, hex.EncodeToString(sum[:])
}

func startLocalHysteria2Server(t *testing.T, auth string) *localHysteria2Server {
	t.Helper()
	requests := make(chan localHysteria2Request, 8)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case requests <- localHysteria2Request{
			Method: r.Method, Path: r.URL.Path, Host: r.Host, UserAgent: r.Header.Get("User-Agent"),
		}:
		default:
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(target.Close)
	endpoint, err := url.Parse(target.URL)
	if err != nil {
		t.Fatalf("parse target URL: %v", err)
	}

	certPEM, keyPEM, pin := localHysteria2Certificate(t)
	port := freeUDPPort(t)
	config, err := json.Marshal(map[string]any{
		"log": map[string]any{"loglevel": "none"},
		"inbounds": []any{map[string]any{
			"listen": "127.0.0.1", "port": port, "protocol": "hysteria",
			"settings": map[string]any{
				"version": 2,
				"users":   []any{map[string]any{"auth": auth, "email": "local-test"}},
			},
			"streamSettings": map[string]any{
				"network":  "hysteria",
				"security": "tls",
				"tlsSettings": map[string]any{
					"certificates": []any{map[string]any{
						"certificate": strings.Split(strings.TrimSpace(certPEM), "\n"),
						"key":         strings.Split(strings.TrimSpace(keyPEM), "\n"),
					}},
				},
				"hysteriaSettings": map[string]any{"version": 2, "auth": auth},
			},
		}},
		"outbounds": []any{map[string]any{
			"protocol": "freedom",
			"settings": map[string]any{
				"redirect":   endpoint.Host,
				"finalRules": []any{map[string]any{"action": "allow", "ip": []string{"127.0.0.1/32"}}},
			},
		}},
	})
	if err != nil {
		t.Fatalf("marshal Hysteria2 server config: %v", err)
	}
	server, err := xray.StartInstance("json", config)
	if err != nil {
		t.Fatalf("start local Hysteria2 server: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return &localHysteria2Server{
		port:     port,
		pin:      pin,
		target:   "http://hy-probe.invalid/generate_204",
		requests: requests,
	}
}

func newHysteria2ProbeService(t *testing.T, server *localHysteria2Server, secret string) *Service {
	t.Helper()
	svc, _ := newTestService(t)
	engine := core.New()
	t.Cleanup(func() { _ = engine.Stop() })
	svc.engine = engine

	raw, err := json.Marshal(map[string]any{
		"security":             "tls",
		"sni":                  "hysteria2.test",
		"pinnedPeerCertSha256": server.pin,
	})
	if err != nil {
		t.Fatalf("marshal node outbound: %v", err)
	}
	if err := svc.AddTestProfile(store.Profile{
		ID: "hy", Name: "hy", Protocol: store.ProtoHysteria2,
		Address: "127.0.0.1", Port: server.port, RawOutbound: raw,
	}, secret); err != nil {
		t.Fatalf("AddTestProfile: %v", err)
	}
	d, err := svc.store.Load()
	if err != nil {
		t.Fatalf("load store: %v", err)
	}
	d.Settings.ProbeURL = server.target
	d.Settings.MixedPort = freePort(t)
	d.Settings.LatencyConcurrency = 1
	d.Settings.LatencyTimeoutMS = 5000
	if err := svc.store.SetSettings(d.Settings); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	if err := svc.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	return svc
}

func awaitLocalHysteria2Request(t *testing.T, server *localHysteria2Server) localHysteria2Request {
	t.Helper()
	select {
	case req := <-server.requests:
		return req
	case <-time.After(8 * time.Second):
		t.Fatal("local Hysteria2 server did not receive the probe request")
		return localHysteria2Request{}
	}
}

func assertLocalHysteria2Request(t *testing.T, req localHysteria2Request) {
	t.Helper()
	if req.Method != http.MethodGet || req.Path != "/generate_204" || req.Host != "hy-probe.invalid" {
		t.Fatalf("proxied request = %+v, want GET /generate_204 for hy-probe.invalid", req)
	}
	if req.UserAgent == "" || strings.Contains(strings.ToLower(req.UserAgent), "go-http-client") {
		t.Fatalf("probe User-Agent = %q, want probe-scope disguised UA", req.UserAgent)
	}
}

// 本地回环真实 Hysteria2 端到端：vRay 的真实 core.Engine/clientForNode
// 通过临时 Xray Hysteria2 服务端发出 HTTP GET，目标服务收到请求后返回 204。
func TestRealHysteria2ProxyLatencyEndToEnd(t *testing.T) {
	const (
		serverAuth = "local-hy2-server-auth-7f3c"
		clientAuth = "local-hy2-client-auth-9b2e"
	)
	t.Run("TestAll and TestNode", func(t *testing.T) {
		server := startLocalHysteria2Server(t, serverAuth)
		svc := newHysteria2ProbeService(t, server, serverAuth)

		svc.TestAll()
		svc.Prober().Wait()
		got := svc.Latencies()["hy"]
		if got.State != probe.OK || got.Error != "" || got.MS < 0 {
			t.Fatalf("TestAll Hysteria2 latency = %+v, want ok", got)
		}
		assertLocalHysteria2Request(t, awaitLocalHysteria2Request(t, server))

		svc.TestNode("hy")
		assertLocalHysteria2Request(t, awaitLocalHysteria2Request(t, server))
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			res := svc.Latency("hy")
			if res.State == probe.OK && res.Error == "" && !svc.Testing() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if res := svc.Latency("hy"); res.State != probe.OK || res.Error != "" {
			t.Fatalf("TestNode Hysteria2 latency = %+v, want ok", res)
		}
		if svc.Testing() {
			t.Fatal("TestNode Hysteria2 probe is still running")
		}
	})

	t.Run("failure hides test credentials", func(t *testing.T) {
		server := startLocalHysteria2Server(t, serverAuth)
		svc := newHysteria2ProbeService(t, server, clientAuth)

		svc.TestAll()
		svc.Prober().Wait()
		got := svc.Latencies()["hy"]
		if got.State != probe.Failed || got.Error == "" {
			t.Fatalf("wrong-auth Hysteria2 latency = %+v, want failed with a diagnostic error", got)
		}
		if !strings.Contains(strings.ToLower(got.Error), "auth failed code") {
			t.Fatalf("wrong-auth Hysteria2 latency = %+v, want concrete auth failed cause", got)
		}
		for _, leaked := range []string{serverAuth, clientAuth, "127.0.0.1", "hysteria2.test", "hy-probe.invalid"} {
			if strings.Contains(got.Error, leaked) {
				t.Fatalf("probe error leaked %q: %s", leaked, got.Error)
			}
		}
		select {
		case req := <-server.requests:
			t.Fatalf("unauthenticated request reached the target server: %+v", req)
		default:
		}
	})

	t.Run("connected main engine", func(t *testing.T) {
		server := startLocalHysteria2Server(t, serverAuth)
		svc := newHysteria2ProbeService(t, server, serverAuth)
		if err := svc.connectForTest("hy"); err != nil {
			t.Fatalf("connect real Hysteria2 node: %v", err)
		}
		engine, ok := svc.engine.(*core.Engine)
		if !ok || !engine.Running() {
			t.Fatal("real core.Engine is not running after connect")
		}

		svc.TestNode("hy")
		assertLocalHysteria2Request(t, awaitLocalHysteria2Request(t, server))
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			res := svc.Latency("hy")
			if res.State == probe.OK && res.Error == "" && !svc.Testing() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if res := svc.Latency("hy"); res.State != probe.OK || res.Error != "" {
			t.Fatalf("connected Hysteria2 latency = %+v, want ok", res)
		}
		if svc.State().Snapshot().Phase != PhaseConnected || !engine.Running() {
			t.Fatalf("probing disturbed the live connection: phase=%s running=%v",
				svc.State().Snapshot().Phase, engine.Running())
		}
	})
}
