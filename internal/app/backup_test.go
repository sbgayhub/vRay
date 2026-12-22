package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sbgayhub/vray/internal/app/backup"
	"github.com/sbgayhub/vray/internal/core/configgen"
	"github.com/sbgayhub/vray/internal/store"
)

func TestBackupExportImportRoundTrip(t *testing.T) {
	svc, _ := newTestService(t)
	rawOb, _ := json.Marshal(configgen.Outbound{
		Name:           "wg-secret",
		Protocol:       "wireguard",
		Address:        "wg.example.com",
		Port:           51820,
		Secret:         "inline-secret-leak",
		PeerPublicKey:  "peer-pub-keep",
		PreSharedKey:   "wg-psk-leak",
		FinalMask:      "salamander",
		FinalMaskParam: "salamander-pass-leak",
		Headers: map[string]string{
			"Authorization": "Bearer auth-leak",
			"User-Agent":    "Mozilla/5.0",
		},
	})
	p := store.Profile{
		ID:          "p-wg",
		Name:        "wg-secret",
		Protocol:    store.ProtoWireGuard,
		Address:     "wg.example.com",
		Port:        51820,
		RawOutbound: rawOb,
	}
	if err := svc.AddTestProfile(p, "wg-privkey"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveLANPassword("lan-pass-leak"); err != nil {
		t.Fatal(err)
	}
	svc.SaveRule(store.Rule{
		ID: "r1", Name: "来源规则", Enabled: true, Sources: []string{"192.168.1.9"}, Outbound: configgen.TagDirect,
	})
	waitForCondition(t, "backup rule saved", func() bool {
		return len(svc.State().Snapshot().Rules) == 1
	})
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	raw, err := svc.ExportBackup(true)
	if err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}
	text := string(raw)
	for _, leak := range []string{"inline-secret-leak", "wg-psk-leak", "salamander-pass-leak", "auth-leak", "lan-pass-leak", "lan-auth-pass"} {
		if strings.Contains(text, leak) {
			t.Fatalf("ExportBackup leaked %q:\n%s", leak, text)
		}
	}
	if !strings.Contains(text, "peer-pub-keep") || !strings.Contains(text, "192.168.1.9") {
		t.Fatalf("ExportBackup dropped non-secret fields:\n%s", text)
	}

	// 导入到新服务，验证设置、规则、节点恢复，且悬空 ActiveProfile 被清理。
	svc2, _ := newTestService(t)
	var payload backup.Payload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal backup: %v", err)
	}
	payload.Settings.ActiveProfile = "missing-node-id"
	modified, _ := json.Marshal(payload)
	if err := svc2.ImportBackup(modified); err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	d2, err := svc2.store.Load()
	if err != nil {
		t.Fatalf("store.Load: %v", err)
	}
	if d2.Settings.ActiveProfile != "" {
		t.Fatalf("dangling ActiveProfile = %q, want empty", d2.Settings.ActiveProfile)
	}
	if len(d2.Rules) != 1 || len(d2.Profiles) != 1 {
		t.Fatalf("restored counts rules=%d profiles=%d", len(d2.Rules), len(d2.Profiles))
	}

	// 非法 JSON / 不支持版本 / 越界设置应被拒绝。
	for _, bad := range []string{
		`{`,
		`{"version": 99}`,
		`{"version": 1, "settings": {"mixedPort": 99999}}`,
		`{"version": 1, "settings": {"theme": "neon"}}`,
	} {
		if err := svc2.ImportBackup([]byte(bad)); err == nil {
			t.Errorf("ImportBackup accepted invalid payload %s", bad)
		}
	}
}
