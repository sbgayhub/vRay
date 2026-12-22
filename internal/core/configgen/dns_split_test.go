package configgen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mdns "github.com/miekg/dns"
	dnstypes "github.com/xtls/xray-core/app/dns/types"
	xlog "github.com/xtls/xray-core/common/log"
	"github.com/xtls/xray-core/core"
)

type generatedDNSServer struct {
	Address      string   `json:"address"`
	Domains      []string `json:"domains,omitempty"`
	SkipFallback *bool    `json:"skipFallback,omitempty"`
}

type generatedDNSConfig struct {
	DNS struct {
		Servers []generatedDNSServer `json:"servers"`
	} `json:"dns"`
}

func dnsInput() Input {
	return Input{Active: Outbound{Name: "local", Protocol: "socks", Address: "127.0.0.1", Port: 1}, Mode: ModeSystemProxy,
		Settings: Settings{MixedPort: 2080, DNSQueryStrategy: "UseIPv4"}}
}

func mustBuild(t *testing.T, in Input) []byte {
	t.Helper()
	raw, diags, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v (diagnostics: %+v)", err, diags)
	}
	return raw
}

func decodeJSON(t *testing.T, raw []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(raw, target); err != nil {
		t.Fatal(err)
	}
}

func withXray(t *testing.T, raw []byte, fn func(*core.Instance)) {
	t.Helper()
	cfg, err := core.LoadConfig("json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("core.LoadConfig: %v", err)
	}
	instance, err := core.New(cfg)
	if err != nil {
		t.Fatalf("core.New: %v", err)
	}
	defer instance.Close()
	fn(instance)
}

func lookup(t *testing.T, instance *core.Instance, domain, want string, timeout time.Duration) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ips, _, err := instance.DNS.LookupIP(ctx, domain, dnstypes.IPOption{IPv4Enable: true})
	if err != nil || len(ips) == 0 {
		t.Fatalf("LookupIP(%q) = %v, %v", domain, ips, err)
	}
	got := ips[0].String()
	if want != "" && got != want {
		t.Fatalf("LookupIP(%q) = %q, want %q", domain, got, want)
	}
	return got
}

func TestDevNetSplitDNSConfigStructure(t *testing.T) {
	in := dnsInput()
	in.Settings.DNSServers, in.Settings.DomesticDNS = []string{"https://1.1.1.1/dns-query"}, "223.5.5.5"
	in.Settings.FakeDNS, in.Settings.GeoReady, in.Settings.DNSExpectCNIPs = true, true, true
	in.DevNet = &DevNetOverlay{
		SplitDNS: []DevNetSplitDNS{
			{Server: "100.100.100.100", Domains: []string{"domain:ts.net", "domain:beta.tailscale.net"}},
			{Server: "100.100.100.101", Domains: []string{"domain:et.net"}},
		},
		MeshDNSServer: "100.100.100.100", MeshDNSDomain: []string{"domain:legacy.ts.net"},
		LocalDNS: []string{"domain:test", "domain:corp.acme.internal"},
	}
	raw := mustBuild(t, in)
	var generated generatedDNSConfig
	decodeJSON(t, raw, &generated)
	wantAddress := []string{"fakedns", "100.100.100.100", "100.100.100.101", "100.100.100.100", "localhost", "223.5.5.5", "https://1.1.1.1/dns-query"}
	if len(generated.DNS.Servers) != len(wantAddress) {
		t.Fatalf("DNS servers = %+v", generated.DNS.Servers)
	}
	for i, want := range wantAddress {
		got := generated.DNS.Servers[i]
		skip := i > 0 && i < 5
		if got.Address != want || (got.SkipFallback != nil) != skip || (skip && !*got.SkipFallback) {
			t.Fatalf("DNS server %d = %+v, want address %q skipFallback=%v", i, got, want, skip)
		}
	}
	if !slices.Equal(generated.DNS.Servers[1].Domains, []string{"domain:ts.net", "domain:beta.tailscale.net"}) ||
		!slices.Equal(generated.DNS.Servers[5].Domains, []string{"geosite:cn"}) {
		t.Fatal("split or geo DNS fields changed")
	}

	in.Settings.GeoReady = false
	raw = mustBuild(t, in)
	if bytes.Contains(raw, []byte("geosite:cn")) {
		t.Fatal("without geo data, domestic DNS must remain domain-neutral")
	}
}

func TestDevNetSplitDNSRequiresGeneralUpstream(t *testing.T) {
	split := &DevNetOverlay{
		SplitDNS:      []DevNetSplitDNS{{Server: "100.100.100.101", Domains: []string{"domain:et.net"}}},
		MeshDNSServer: "100.100.100.100", MeshDNSDomain: []string{"domain:ts.net"},
		LocalDNS: []string{"domain:test"},
	}
	cases := []struct {
		name     string
		fake     bool
		servers  []string
		domestic string
		dev      *DevNetOverlay
		wantErr  bool
	}{
		{"split-only", false, nil, "", split, true},
		{"fakedns-only", true, []string{"fakedns"}, "", split, true},
		{"fakedns-plus-public-ok", true, []string{"udp://127.0.0.1:5353"}, "", split, false},
		{"domestic-ok", false, nil, "223.5.5.5", split, false},
		{"no-split-ok", false, nil, "", &DevNetOverlay{Domains: []string{"domain:test"}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := dnsInput()
			in.Settings.FakeDNS, in.Settings.DNSServers, in.Settings.DomesticDNS = tc.fake, tc.servers, tc.domestic
			in.DevNet = tc.dev
			raw, diags, err := Build(in)
			if tc.wantErr != errors.Is(err, ErrInvalid) || (tc.wantErr && len(raw) != 0) {
				t.Fatalf("Build = (%d bytes, %v), want error=%v; diagnostics: %+v", len(raw), err, tc.wantErr, diags)
			}
		})
	}
}

type localDNS struct {
	url    string
	mu     sync.Mutex
	counts map[string]int
}

func startLocalDNS(t *testing.T, ip string, silentPublic bool) *localDNS {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	s := &localDNS{url: "udp://" + pc.LocalAddr().String(), counts: map[string]int{}}
	started := make(chan struct{})
	done := make(chan error, 1)
	server := &mdns.Server{PacketConn: pc, NotifyStartedFunc: func() { close(started) }, Handler: mdns.HandlerFunc(func(w mdns.ResponseWriter, r *mdns.Msg) {
		if len(r.Question) == 0 {
			return
		}
		q := r.Question[0]
		name := strings.ToLower(strings.TrimSuffix(q.Name, "."))
		s.mu.Lock()
		s.counts[name]++
		s.mu.Unlock()
		if silentPublic && strings.HasPrefix(name, "silent-") {
			return
		}
		addr := net.ParseIP(ip).To4()
		if q.Qtype != mdns.TypeA || addr == nil {
			return
		}
		resp := new(mdns.Msg)
		resp.SetReply(r)
		resp.Answer = []mdns.RR{&mdns.A{
			Hdr: mdns.RR_Header{Name: q.Name, Rrtype: mdns.TypeA, Class: mdns.ClassINET, Ttl: 30},
			A:   addr,
		}}
		_ = w.WriteMsg(resp)
	})}
	go func() { done <- server.ActivateAndServe() }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("start local DNS: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("start local DNS timed out")
	}
	t.Cleanup(func() {
		if err := server.Shutdown(); err != nil {
			t.Errorf("shutdown local DNS: %v", err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("local DNS server: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("local DNS shutdown timed out")
		}
	})
	return s
}

func (s *localDNS) count(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[strings.ToLower(strings.TrimSuffix(name, "."))]
}

func stripSkipFallback(t *testing.T, raw []byte) []byte {
	t.Helper()
	var doc map[string]any
	decodeJSON(t, raw, &doc)
	for _, item := range doc["dns"].(map[string]any)["servers"].([]any) {
		delete(item.(map[string]any), "skipFallback")
	}
	out, _ := json.Marshal(doc)
	return out
}

type logCapture struct {
	lines []string
}

func (h *logCapture) Handle(msg xlog.Message) {
	line := msg.String()
	if strings.Contains(line, "will use DNS in order:") {
		h.lines = append(h.lines, line)
	}
}

func (*logCapture) Severity() xlog.Severity { return xlog.Severity_Debug }

func (h *logCapture) decision(name string) string {
	for _, line := range h.lines {
		if strings.Contains(line, name) {
			return line
		}
	}
	return ""
}

type silentLogs struct{}

func (silentLogs) Handle(xlog.Message)     {}
func (silentLogs) Severity() xlog.Severity { return xlog.Severity_Warning }

func TestDevNetSplitDNSXrayBehavior(t *testing.T) {
	tsIP, etIP, publicIP := "100.100.100.100", "100.100.100.101", "198.51.100.20"
	for _, parallel := range []bool{false, true} {
		mode := map[bool]string{false: "serial", true: "parallel"}[parallel]
		t.Run(mode, func(t *testing.T) {
			tsServer := startLocalDNS(t, tsIP, true)
			etServer := startLocalDNS(t, etIP, true)
			publicServer := startLocalDNS(t, publicIP, false)
			in := dnsInput()
			in.Settings.DNSServers = []string{publicServer.url}
			in.Settings.DNSEnableParallelQuery = parallel
			in.DevNet = &DevNetOverlay{SplitDNS: []DevNetSplitDNS{
				{Server: tsServer.url, Domains: []string{"domain:ts.net", "domain:beta.tailscale.net"}},
				{Server: etServer.url, Domains: []string{"domain:et.net"}},
			}}
			raw := mustBuild(t, in)

			withXray(t, raw, func(instance *core.Instance) {
				publicName := "silent-" + mode + ".example.com"
				lookup(t, instance, publicName, publicIP, time.Second)
				if tsServer.count(publicName) != 0 || etServer.count(publicName) != 0 || publicServer.count(publicName) == 0 {
					t.Fatalf("public %s split=%d/%d public=%d", mode, tsServer.count(publicName), etServer.count(publicName), publicServer.count(publicName))
				}
				hit := func(host, want string, owner, other *localDNS) {
					lookup(t, instance, host, want, 2*time.Second)
					if owner.count(host) == 0 || other.count(host) != 0 {
						t.Fatalf("%s did not hit only its split DNS", host)
					}
				}
				hit("host.ts.net", tsIP, tsServer, etServer)
				hit("host.et.net", etIP, etServer, tsServer)
			})

			legacyName := "legacy-" + mode + ".example.com"
			withXray(t, stripSkipFallback(t, raw), func(instance *core.Instance) {
				lookup(t, instance, legacyName, tsIP, 2*time.Second)
				if tsServer.count(legacyName) == 0 {
					t.Fatalf("legacy %s did not query split DNS", mode)
				}
			})

			systemIn := in
			systemIn.DevNet = &DevNetOverlay{LocalDNS: []string{"full:localhost"}}
			systemRaw := mustBuild(t, systemIn)
			if !bytes.Contains(systemRaw, []byte(`"skipFallback": true`)) {
				t.Fatal("refusing public lookup: system DNS entry lacks skipFallback guard")
			}
			withXray(t, systemRaw, func(instance *core.Instance) {
				capture := &logCapture{}
				xlog.RegisterHandler(capture)
				defer xlog.RegisterHandler(silentLogs{})
				systemName := "system-" + mode + ".example.com"
				lookup(t, instance, systemName, publicIP, 2*time.Second)
				if line := capture.decision(systemName); line == "" || strings.Contains(line, "localhost") {
					t.Fatalf("Xray selected localhost for public %s: %q", mode, line)
				}
				got := lookup(t, instance, "localhost", "", 2*time.Second)
				if ip := net.ParseIP(got); ip == nil || !ip.IsLoopback() {
					t.Fatalf("matched localhost = %q, want loopback", got)
				}
				if line := capture.decision("localhost"); !strings.Contains(line, "will use DNS in order: [localhost") {
					t.Fatalf("matched localhost did not select localhost DNS: %q", line)
				}
			})
		})
	}
}
