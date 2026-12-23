package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/sbgayhub/vray/internal/store"
	"github.com/sbgayhub/vray/internal/ui/rules"
)

func TestNodesProtoFilterDedupeAndQRDialog(t *testing.T) {
	r, svc := newRoot(t)
	if err := svc.AddTestProfile(store.Profile{
		ID: "p-vless-1", Name: "Tokyo VLESS", Protocol: store.ProtoVLESS, Address: "jp.example.com", Port: 443,
	}, "11111111-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddTestProfile(store.Profile{
		ID: "p-vless-dup", Name: "Tokyo VLESS Dup", Protocol: store.ProtoVLESS, Address: "jp.example.com", Port: 443,
	}, "22222222-2222-3333-4444-555555555555"); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddTestProfile(store.Profile{
		ID: "p-trojan", Name: "US Trojan", Protocol: store.ProtoTrojan, Address: "us.example.com", Port: 443,
	}, "trojan-pass"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(); err != nil {
		t.Fatal(err)
	}

	r.cur, r.route = PageNodes, pageRoutes[PageNodes].ID
	tr := ui.NewTester(r.View, 1180, 820)
	tr.Frame()

	// 点击协议筛选只看 TROJAN
	if err := tr.Click("筛选协议 trojan"); err != nil {
		t.Fatalf("click trojan filter: %v", err)
	}
	tr.Frame()
	if got := r.nodes.VisibleProfiles(svc.State().Snapshot()); len(got) != 1 || got[0].ID != "p-trojan" {
		t.Fatalf("proto filter got %+v", got)
	}
	if err := tr.Click("筛选协议 全部"); err != nil {
		t.Fatalf("reset proto filter: %v", err)
	}
	tr.Frame()

	// 点击清理重复节点按钮
	if err := tr.Click("清理重复节点"); err != nil {
		t.Fatalf("click dedupe: %v", err)
	}
	tr.Frame()
	if got := len(svc.State().Snapshot().Profiles); got != 2 {
		t.Fatalf("profiles after dedupe = %d, want 2", got)
	}

	// 打开存活节点的二维码弹窗并验证矩阵生成
	survivor := svc.State().Snapshot().Profiles[0]
	r.nodes.OpenQR(svc, survivor.ID, survivor.Name)
	tr.Frame()
	if !r.nodes.QR.Open || len(r.nodes.QR.Matrix) < 21 || r.nodes.QR.Link == "" {
		t.Fatalf("invalid QR state: open=%v matrix=%d link=%q err=%q", r.nodes.QR.Open, len(r.nodes.QR.Matrix), r.nodes.QR.Link, r.nodes.QR.ErrMsg)
	}
	if !tr.HasText("节点二维码") {
		t.Fatal("QR modal title not visible")
	}
}

func TestRuleFormSupportsSourceMatchers(t *testing.T) {
	var f rules.Form
	f.BlankRule()
	if f.HasMatcher() {
		t.Fatal("blank rule should not have matcher")
	}
	f.Sources = "192.168.1.50\n10.0.0.0/24"
	if !f.HasMatcher() {
		t.Fatal("source-only rule should be considered valid matcher")
	}
	got := f.Rule()
	if len(got.Sources) != 2 || got.Sources[0] != "192.168.1.50" || got.Sources[1] != "10.0.0.0/24" {
		t.Fatalf("rule sources = %#v", got.Sources)
	}
}
