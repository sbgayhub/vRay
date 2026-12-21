package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) *File {
	t.Helper()
	return NewFile(filepath.Join(t.TempDir(), "db.json"))
}

// 新存储会写入默认值，并能将其读回。
func TestLoadCreatesDefaults(t *testing.T) {
	s := newStore(t)
	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d, want %d", d.SchemaVersion, SchemaVersion)
	}
	if d.Settings.MixedPort != DefaultSettings().MixedPort {
		t.Fatalf("settings not defaulted: %+v", d.Settings)
	}
	if d.Settings.LatencyConcurrency != DefaultSettings().LatencyConcurrency ||
		d.Settings.LatencyTimeoutMS != DefaultSettings().LatencyTimeoutMS {
		t.Fatalf("latency settings not defaulted: %+v", d.Settings)
	}
	if !d.Settings.AutoUpdateChecks {
		t.Fatal("new profiles should enable the once-daily update check")
	}
	if d.Settings.TermsAcceptedVersion != 0 {
		t.Fatal("new profiles must require the legal agreement")
	}
	if _, err := os.Stat(s.Path()); err != nil {
		t.Fatalf("file not created: %v", err)
	}
}

// 节点配置可往返保存读取，更新会替换而不是重复添加。
func TestPutProfileInsertsThenUpdates(t *testing.T) {
	s := newStore(t)
	p := Profile{ID: "p1", Name: "tokyo", Protocol: ProtoVLESS, Address: "jp.example.com", Port: 443}
	if err := s.PutProfile(p); err != nil {
		t.Fatalf("PutProfile: %v", err)
	}
	p.Name = "tokyo-2"
	if err := s.PutProfile(p); err != nil {
		t.Fatalf("PutProfile update: %v", err)
	}

	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(d.Profiles) != 1 {
		t.Fatalf("%d profiles after update, want 1", len(d.Profiles))
	}
	if d.Profiles[0].Name != "tokyo-2" {
		t.Fatalf("name = %q, want tokyo-2", d.Profiles[0].Name)
	}
	if d.Profiles[0].UpdatedAt.IsZero() {
		t.Fatal("UpdatedAt not stamped")
	}
}

// GetProfile 对未知 id 报告 ErrNotFound。
func TestGetProfileNotFound(t *testing.T) {
	s := newStore(t)
	if _, err := s.GetProfile("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

// 删除节点配置时只会移除指定的项。
func TestDeleteProfiles(t *testing.T) {
	s := newStore(t)
	for _, id := range []string{"a", "b", "c"} {
		if err := s.PutProfile(Profile{ID: id, Name: id}); err != nil {
			t.Fatalf("PutProfile %s: %v", id, err)
		}
	}
	if err := s.DeleteProfiles([]string{"b", "unknown"}); err != nil {
		t.Fatalf("DeleteProfiles: %v", err)
	}
	d, _ := s.Load()
	if len(d.Profiles) != 2 {
		t.Fatalf("%d profiles left, want 2", len(d.Profiles))
	}
	for _, p := range d.Profiles {
		if p.ID == "b" {
			t.Fatal("b was not deleted")
		}
	}
}

func TestNodeDetailsFollowRetainedProfileIDs(t *testing.T) {
	s := newStore(t)
	d, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Profiles = []Profile{{ID: "a"}, {ID: "b"}}
	d.NodeDetails = map[string]NodeIPInfo{
		"a": {IP: "8.8.8.8"}, "b": {IP: "8.8.4.4"}, "orphan": {IP: "1.1.1.1"},
	}
	d.NodeSpeeds = map[string]DownloadSpeed{"a": {BytesPerSecond: 100}, "b": {BytesPerSecond: 200}, "orphan": {BytesPerSecond: 300}}
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Load()
	if len(d.NodeDetails) != 2 || len(d.NodeSpeeds) != 2 {
		t.Fatal("orphan metadata was persisted")
	}
	if err := s.PutProfile(Profile{ID: "a", Name: "Changed", Address: "changed.example.com", Port: 443}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProfiles([]string{"b"}); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Load()
	if len(d.NodeDetails) != 1 || d.NodeDetails["a"].IP != "8.8.8.8" {
		t.Fatal("profile edit or deletion did not preserve the correct metadata")
	}
	if len(d.NodeSpeeds) != 1 || d.NodeSpeeds["a"].BytesPerSecond != 100 {
		t.Fatal("profile edit/deletion did not retain the correct speed")
	}
	d.Profiles = nil
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	d, _ = s.Load()
	if len(d.NodeDetails) != 0 || len(d.NodeSpeeds) != 0 {
		t.Fatal("whole-data profile removal left exit metadata behind")
	}
}

// 订阅源和设置可往返保存读取。
func TestSourcesAndSettings(t *testing.T) {
	s := newStore(t)
	if err := s.PutSource(Source{ID: "s1", Name: "sub", Enabled: true}); err != nil {
		t.Fatalf("PutSource: %v", err)
	}
	want := DefaultSettings()
	want.MixedPort = 7890
	if err := s.SetSettings(want); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}

	d, _ := s.Load()
	if len(d.Sources) != 1 || d.Sources[0].ID != "s1" {
		t.Fatalf("sources = %+v", d.Sources)
	}
	if d.Settings.MixedPort != 7890 {
		t.Fatalf("port = %d, want 7890", d.Settings.MixedPort)
	}

	if err := s.DeleteSource("s1"); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if d, _ := s.Load(); len(d.Sources) != 0 {
		t.Fatal("source not deleted")
	}
}

// 来自更新版本构建的文件会被拒绝，而不会静默降级。
func TestMigrationRefusesNewerSchema(t *testing.T) {
	s := newStore(t)
	raw := []byte(`{"schemaVersion": 99, "settings": {"mixedPort": 2080}}`)
	if err := os.WriteFile(s.Path(), raw, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := s.Load(); err == nil {
		t.Fatal("expected an error for a newer schema")
	}
}

// 没有 schemaVersion（版本 0）的文件会被升级并补上默认值。
func TestMigrationFillsDefaultsForOldFile(t *testing.T) {
	s := newStore(t)
	raw := []byte(`{"profiles": [{"id": "p1", "name": "old"}]}`)
	if err := os.WriteFile(s.Path(), raw, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d, want %d", d.SchemaVersion, SchemaVersion)
	}
	if d.Settings.MixedPort == 0 {
		t.Fatal("settings were not defaulted")
	}
	if d.Settings.LatencyConcurrency == 0 || d.Settings.LatencyTimeoutMS == 0 {
		t.Fatalf("latency settings were not defaulted: %+v", d.Settings)
	}
	if len(d.Profiles) != 1 {
		t.Fatal("profiles were lost")
	}
}

func TestMigrationSchemaOneEnablesDailyUpdateChecks(t *testing.T) {
	s := newStore(t)
	raw := []byte(`{"schemaVersion":1,"settings":{"mixedPort":2080,"autoUpdateChecks":false}}`)
	if err := os.WriteFile(s.Path(), raw, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.SchemaVersion != SchemaVersion {
		t.Fatalf("schema = %d, want %d", d.SchemaVersion, SchemaVersion)
	}
	if !d.Settings.AutoUpdateChecks {
		t.Fatal("schema 1 migration did not enable daily update checks")
	}
	if d.Settings.TermsAcceptedVersion != 0 {
		t.Fatal("migration accepted legal terms on the user's behalf")
	}
}

func TestLoadMissingPortDoesNotWipeOtherSettings(t *testing.T) {
	s := newStore(t)
	raw := []byte(`{"schemaVersion":2,"settings":{"language":"en","theme":"dark","termsAcceptedVersion":1,"mode":"direct"}}`)
	if err := os.WriteFile(s.Path(), raw, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.Settings.MixedPort != DefaultSettings().MixedPort {
		t.Fatalf("port = %d, want default", d.Settings.MixedPort)
	}
	if d.Settings.Language != "en" || d.Settings.Theme != "dark" || d.Settings.TermsAcceptedVersion != 1 {
		t.Fatalf("existing settings were wiped: %+v", d.Settings)
	}
	if d.Settings.Mode != "system-proxy" || d.Settings.RoutingMode != "direct" {
		t.Fatalf("legacy direct mode not migrated cleanly: %+v", d.Settings)
	}
}

// 重复保存是安全的，并会留下有效 JSON。
func TestSaveIsRepeatableAndValid(t *testing.T) {
	s := newStore(t)
	for i := 0; i < 50; i++ {
		if err := s.PutProfile(Profile{ID: "p", Name: "n"}); err != nil {
			t.Fatalf("iteration %d: %v", i, err)
		}
	}
	raw, err := os.ReadFile(s.Path())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("file is not valid JSON: %v", err)
	}
	// 原子写入不会留下临时文件。
	entries, _ := os.ReadDir(filepath.Dir(s.Path()))
	for _, e := range entries {
		if e.Name() != "db.json" {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

// 新字段（Stealth/Tun/DNS/AllowLAN/LANAuth/Source 过滤与自动测速/Rule.Sources）可完整往返持久化。
func TestV3FieldsRoundTrip(t *testing.T) {
	s := newStore(t)
	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	d.Settings.AllowLAN = true
	d.Settings.LANAuth = true
	d.Settings.LANUser = "lan-user"
	d.Settings.LANPassRef = "secret:lan-pass"
	d.Settings.Tun = &TunSettings{
		WFPBlockLeak: true,
		AutoDNS:      false,
		MTU:          9000,
		OutInterface: "Ethernet0",
		RouteTable:   "ipv4-only",
	}
	d.Settings.Stealth = &StealthConfig{
		UAPreset:      "firefox-win",
		CustomUA:      "CustomAgent/1.0",
		AlignHeaders:  true,
		Scopes:        map[string]bool{"sub": true, "probe": false, "transport": true},
		UTLS:          "firefox",
		SyncUTLS:      false,
		TLSFragment:   true,
		FragMode:      "1-3",
		FragLen:       "20-40",
		FragInterval:  "5-15",
		ECHEnabled:    true,
		ECHDoH:        "https://dns.google/dns-query",
		NoStdTLSProbe: true,
		UDPNoise:      true,
		NoiseType:     "base64",
		NoisePacket:   "32-128",
	}
	d.Settings.DNS = &DNSKernelConfig{
		Mode:                "fakedns",
		DomainStrategy:      "IPOnDemand",
		QueryStrategy:       "UseIPv4",
		EnableParallelQuery: false,
		DomesticDNS:         "https://1.12.12.12/dns-query",
		RemoteDNS:           "https://8.8.8.8/dns-query",
		ExpectIPs:           false,
		ServeStale:          false,
		RouteOnly:           true,
		SniffExcluded:       []string{"example.internal"},
		Hosts:               []StaticHost{{Domain: "local.test", IP: "127.0.0.1"}},
		BlockQUIC:           true,
		MuxEnabled:          true,
		MuxConcurrency:      16,
		XUDPEnabled:         true,
		XUDPConcurrency:     32,
		XUDPProxyUDP443:     "allow",
		TCPFastOpen:         true,
		TCPMPTCP:            true,
		HappyEyeballs:       true,
	}
	d.Sources = []Source{
		{
			ID:            "sub-1",
			Name:          "Airport",
			FetchMode:     "proxy",
			ExcludeRegex:  "(?i)expire|traffic",
			IncludeRegex:  "(?i)hk|jp",
			FilteredCount: 4,
			AutoProbe:     true,
			AutoExit:      true,
			Enabled:       true,
		},
	}
	d.Rules = []Rule{
		{
			ID:       "r1",
			Name:     "LAN Device",
			Enabled:  true,
			Sources:  []string{"192.168.1.10/32", "10.0.0.0/24"},
			Outbound: "direct",
			Order:    1,
		},
	}

	if err := s.Save(d); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}

	if !got.Settings.AllowLAN || !got.Settings.LANAuth || got.Settings.LANUser != "lan-user" || got.Settings.LANPassRef != "secret:lan-pass" {
		t.Fatalf("LAN settings mismatch: %+v", got.Settings)
	}
	if got.Settings.Tun == nil || *got.Settings.Tun != *d.Settings.Tun {
		t.Fatalf("Tun mismatch: got %+v, want %+v", got.Settings.Tun, d.Settings.Tun)
	}
	if got.Settings.Stealth == nil || got.Settings.Stealth.UAPreset != "firefox-win" ||
		got.Settings.Stealth.FragMode != "1-3" || !got.Settings.Stealth.ECHEnabled ||
		!got.Settings.Stealth.NoStdTLSProbe || !got.Settings.Stealth.UDPNoise ||
		got.Settings.Stealth.Scopes["probe"] != false || !got.Settings.Stealth.Scopes["sub"] {
		t.Fatalf("Stealth mismatch: %+v", got.Settings.Stealth)
	}
	if got.Settings.DNS == nil || got.Settings.DNS.Mode != "fakedns" ||
		got.Settings.DNS.MuxConcurrency != 16 || got.Settings.DNS.XUDPConcurrency != 32 ||
		!got.Settings.DNS.BlockQUIC || !got.Settings.DNS.TCPMPTCP || !got.Settings.DNS.HappyEyeballs ||
		len(got.Settings.DNS.SniffExcluded) != 1 || len(got.Settings.DNS.Hosts) != 1 ||
		got.Settings.DNS.Hosts[0].Domain != "local.test" {
		t.Fatalf("DNS mismatch: %+v", got.Settings.DNS)
	}
	if len(got.Sources) != 1 || got.Sources[0].ExcludeRegex != "(?i)expire|traffic" ||
		got.Sources[0].IncludeRegex != "(?i)hk|jp" || got.Sources[0].FilteredCount != 4 ||
		!got.Sources[0].AutoProbe || !got.Sources[0].AutoExit || got.Sources[0].FetchMode != "proxy" {
		t.Fatalf("Source mismatch: %+v", got.Sources)
	}
	if len(got.Rules) != 1 || len(got.Rules[0].Sources) != 2 || got.Rules[0].Sources[0] != "192.168.1.10/32" {
		t.Fatalf("Rule.Sources mismatch: %+v", got.Rules)
	}
}

// 旧版 db.json 不含 v3 指针字段时保持向后兼容，且 Effective* 返回完整默认值。
func TestLegacyDBCompatAndEffectiveDefaults(t *testing.T) {
	s := newStore(t)
	raw := []byte(`{"schemaVersion":2,"settings":{"mixedPort":2080,"mode":"system-proxy"}}`)
	if err := os.WriteFile(s.Path(), raw, 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	d, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.Settings.Tun != nil || d.Settings.Stealth != nil || d.Settings.DNS != nil {
		t.Fatalf("legacy load should keep nil pointers: tun=%v stealth=%v dns=%v", d.Settings.Tun, d.Settings.Stealth, d.Settings.DNS)
	}

	if got, want := d.Settings.EffectiveTun(), DefaultTunSettings(); got != want {
		t.Fatalf("EffectiveTun = %+v, want %+v", got, want)
	}
	gotStealth := d.Settings.EffectiveStealth()
	wantStealth := DefaultStealthConfig()
	if gotStealth.UAPreset != wantStealth.UAPreset || gotStealth.UTLS != wantStealth.UTLS ||
		!gotStealth.AlignHeaders || !gotStealth.SyncUTLS || len(gotStealth.Scopes) != len(wantStealth.Scopes) {
		t.Fatalf("EffectiveStealth = %+v, want %+v", gotStealth, wantStealth)
	}
	gotDNS := d.Settings.EffectiveDNS()
	wantDNS := DefaultDNSKernelConfig()
	if gotDNS.Mode != wantDNS.Mode || gotDNS.DomesticDNS != wantDNS.DomesticDNS ||
		gotDNS.MuxConcurrency != wantDNS.MuxConcurrency || gotDNS.XUDPConcurrency != wantDNS.XUDPConcurrency {
		t.Fatalf("EffectiveDNS = %+v, want %+v", gotDNS, wantDNS)
	}
}

// Effective* 对非空但缺失部分字段的配置补齐默认值，且不修改原指针内容。
func TestEffectiveMethodsFillMissingWithoutMutating(t *testing.T) {
	origTun := &TunSettings{WFPBlockLeak: true, AutoDNS: false, MTU: 0}
	origStealth := &StealthConfig{UAPreset: "safari-mac", AlignHeaders: false, TLSFragment: true}
	origDNS := &DNSKernelConfig{Mode: "remote", MuxEnabled: true, MuxConcurrency: 0, XUDPConcurrency: -1}

	st := Settings{
		Tun:     origTun,
		Stealth: origStealth,
		DNS:     origDNS,
	}

	tun := st.EffectiveTun()
	if !tun.WFPBlockLeak || tun.AutoDNS || tun.MTU != 1500 || tun.OutInterface != "auto" || tun.RouteTable != "default" {
		t.Fatalf("EffectiveTun partial fill = %+v", tun)
	}
	if origTun.MTU != 0 || origTun.OutInterface != "" || origTun.RouteTable != "" {
		t.Fatalf("EffectiveTun mutated original: %+v", origTun)
	}

	stealth := st.EffectiveStealth()
	if stealth.UAPreset != "safari-mac" || stealth.AlignHeaders || !stealth.TLSFragment ||
		stealth.UTLS != "chrome" || stealth.FragMode != "tlshello" || stealth.FragLen != "10-30" ||
		stealth.FragInterval != "10-20" || stealth.ECHDoH == "" || stealth.NoiseType != "rand" ||
		stealth.NoisePacket != "16-64" || len(stealth.Scopes) == 0 {
		t.Fatalf("EffectiveStealth partial fill = %+v", stealth)
	}
	if origStealth.UTLS != "" || origStealth.Scopes != nil {
		t.Fatalf("EffectiveStealth mutated original: %+v", origStealth)
	}

	dns := st.EffectiveDNS()
	if dns.Mode != "remote" || !dns.MuxEnabled || dns.DomainStrategy != "IPIfNonMatch" ||
		dns.QueryStrategy != "UseIP" || dns.DomesticDNS == "" || dns.RemoteDNS == "" ||
		dns.MuxConcurrency != 8 || dns.XUDPConcurrency != 16 || dns.XUDPProxyUDP443 != "reject" {
		t.Fatalf("EffectiveDNS partial fill = %+v", dns)
	}
	if origDNS.MuxConcurrency != 0 || origDNS.XUDPConcurrency != -1 || origDNS.DomainStrategy != "" {
		t.Fatalf("EffectiveDNS mutated original: %+v", origDNS)
	}
}
